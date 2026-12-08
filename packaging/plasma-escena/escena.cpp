// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall
//
// Módulo QML «NekoWallEscena» del fondo de Plasma «NekoWall · Escena»: muestra una escena de Wallpaper Engine que
// dibuja en vivo `nekowall _scene`. Ese proceso deja cada fotograma en memoria compartida (ver internal/scene/live.go);
// aquí se sube a la gráfica tal cual, y se le cuentan el ratón y si debe pararse.

#include <QDir>
#include <QFile>
#include <QImage>
#include <QPointer>
#include <QProcess>
#include <QQmlExtensionPlugin>
#include <QQuickItem>
#include <QQuickWindow>
#include <QSGSimpleTextureNode>
#include <QStandardPaths>
#include <QTimer>
#include <QUuid>
#include <QtQml>

#include <atomic>
#include <cstring>
#include <memory>
#include <fcntl.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>

namespace {
constexpr int kHeader = 4096;
constexpr int kReady = 12, kSeq = 16, kMouseX = 28, kMouseY = 32, kFlags = 36, kBeat = 40, kStatus = 48, kMessage = 64;

// Mapping es la memoria compartida mapeada. La comparten el elemento y las texturas que aún la leen (Qt sube los
// píxeles al dibujar, en su propio hilo): se libera cuando nadie la usa, nunca a mitad de una subida.
struct Mapping {
    uchar *mem;
    size_t size;
    ~Mapping() { munmap(mem, size); }
    Mapping(const Mapping &) = delete;
    Mapping &operator=(const Mapping &) = delete;
};
}

class NekoScene : public QQuickItem {
    Q_OBJECT
    Q_PROPERTY(QString scene READ scene WRITE setScene NOTIFY sceneChanged)
    Q_PROPERTY(QString cli READ cli WRITE setCli NOTIFY cliChanged)
    Q_PROPERTY(int fps READ fps WRITE setFps NOTIFY fpsChanged)
    Q_PROPERTY(double quality READ quality WRITE setQuality NOTIFY qualityChanged)
    Q_PROPERTY(bool paused READ paused WRITE setPaused NOTIFY pausedChanged)
    Q_PROPERTY(bool showing READ showing NOTIFY showingChanged)   // ya llegó algún fotograma
    Q_PROPERTY(QString error READ error NOTIFY errorChanged)

public:
    NekoScene() {
        setFlag(ItemHasContents, true);
        setAcceptHoverEvents(true);
        setAcceptedMouseButtons(Qt::NoButton);   // los clics siguen siendo del escritorio
        m_restart.setSingleShot(true);
        m_restart.setInterval(300);
        connect(&m_restart, &QTimer::timeout, this, &NekoScene::start);
        connect(&m_poll, &QTimer::timeout, this, &NekoScene::poll);
    }
    ~NekoScene() override {
        if (m_window) m_window->removeEventFilter(this);
        stop();
    }

    QString scene() const { return m_scene; }
    QString cli() const { return m_cli; }
    int fps() const { return m_fps; }
    double quality() const { return m_quality; }
    bool paused() const { return m_paused; }
    bool showing() const { return m_showing; }
    QString error() const { return m_error; }

    void setScene(const QString &s) { if (s != m_scene) { m_scene = s; emit sceneChanged(); m_restart.start(); } }
    void setCli(const QString &s) { if (s != m_cli) { m_cli = s; emit cliChanged(); m_restart.start(); } }
    void setFps(int f) { f = qBound(1, f, 144); if (f != m_fps) { m_fps = f; emit fpsChanged(); m_restart.start(); } }
    void setQuality(double q) { q = qBound(0.25, q, 1.0); if (q != m_quality) { m_quality = q; emit qualityChanged(); m_restart.start(); } }
    void setPaused(bool p) { if (p != m_paused) { m_paused = p; emit pausedChanged(); writeFlags(); } }

signals:
    void sceneChanged();
    void cliChanged();
    void fpsChanged();
    void qualityChanged();
    void pausedChanged();
    void showingChanged();
    void errorChanged();

protected:
    void geometryChange(const QRectF &n, const QRectF &o) override {
        QQuickItem::geometryChange(n, o);
        if (n.size() != o.size()) m_restart.start();
    }
    void itemChange(ItemChange c, const ItemChangeData &d) override {
        QQuickItem::itemChange(c, d);
        if (c == ItemSceneChange) {
            // El ratón se mira en toda la ventana del escritorio: los iconos y la capa del escritorio quedan encima del
            // fondo y se quedan con los eventos. El filtro solo mira; no le quita nada a nadie.
            if (m_window) m_window->removeEventFilter(this);
            m_window = d.window;
            if (m_window) m_window->installEventFilter(this);
            m_restart.start();
        }
    }
    bool eventFilter(QObject *o, QEvent *e) override {
        switch (e->type()) {
        case QEvent::MouseMove:
        case QEvent::HoverMove:
        case QEvent::MouseButtonPress:
        case QEvent::MouseButtonRelease: {
            const QPointF p = mapFromScene(static_cast<QSinglePointEvent *>(e)->scenePosition());
            const bool inside = p.x() >= 0 && p.y() >= 0 && p.x() < width() && p.y() < height();
            if (inside) m_mouse = QPointF(p.x() / qMax(1.0, width()), p.y() / qMax(1.0, height()));
            if (inside || m_over != inside) {
                m_over = inside;
                writeFlags();
            }
            break;
        }
        case QEvent::Leave:
            if (m_over) {
                m_over = false;
                writeFlags();
            }
            break;
        default:
            break;
        }
        return QQuickItem::eventFilter(o, e);
    }
    void hoverMoveEvent(QHoverEvent *e) override {
        m_mouse = QPointF(e->position().x() / qMax(1.0, width()), e->position().y() / qMax(1.0, height()));
        m_over = true;
        writeFlags();
        e->ignore();
    }
    void hoverLeaveEvent(QHoverEvent *e) override { m_over = false; writeFlags(); e->ignore(); }

    // updatePaintNode corre en el hilo de dibujo de Qt (con el principal en espera). El fotograma no se copia: la imagen
    // apunta a la memoria compartida (BGRA, como Format_RGB32) y Qt lo sube a la gráfica tal cual.
    QSGNode *updatePaintNode(QSGNode *old, UpdatePaintNodeData *) override {
        auto *node = static_cast<QSGSimpleTextureNode *>(old);
        if (!m_showing) {
            delete node;
            return nullptr;
        }
        if ((m_fresh || !node) && m_map) {
            const uint32_t ready = at<uint32_t>(kReady)->load() & 1;
            const size_t n = size_t(m_w) * m_h * 4;
            auto *keep = new std::shared_ptr<Mapping>(m_map);
            const QImage frame(m_map->mem + kHeader + ready * n, m_w, m_h, m_w * 4, QImage::Format_RGB32,
                               [](void *k) { delete static_cast<std::shared_ptr<Mapping> *>(k); }, keep);
            QSGTexture *t = window()->createTextureFromImage(frame);
            if (!t) return node;
            if (!node) {
                node = new QSGSimpleTextureNode;
                node->setOwnsTexture(true);
                node->setFiltering(QSGTexture::Linear);
            }
            node->setTexture(t);
            m_fresh = false;
        }
        node->setRect(boundingRect());
        return node;
    }

private:
    // start lanza (o relanza) el proceso que dibuja, al tamaño del fondo en píxeles reales.
    void start() {
        stop();
        if (m_scene.isEmpty() || m_cli.isEmpty() || !window() || width() < 2 || height() < 2) return;
        const qreal dpr = window()->effectiveDevicePixelRatio();
        m_w = int(width() * dpr * m_quality) & ~1;
        m_h = int(height() * dpr * m_quality) & ~1;
        const QString dir = QStandardPaths::writableLocation(QStandardPaths::RuntimeLocation) + "/nekowall";
        QDir().mkpath(dir);
        m_path = dir + "/escena-" + QUuid::createUuid().toString(QUuid::Id128) + ".shm";
        m_proc = new QProcess(this);
        m_proc->setProcessChannelMode(QProcess::ForwardedChannels);
        connect(m_proc, &QProcess::finished, this, [this](int code, QProcess::ExitStatus) {
            setError(m_lastMessage.isEmpty() ? QStringLiteral("el dibujado de la escena terminó (código %1)").arg(code) : m_lastMessage);
            if (++m_crashes < 5) QTimer::singleShot(3000 * m_crashes, this, &NekoScene::start);
        });
        m_proc->start(m_cli, {"_scene", m_scene, "--shm", m_path, "--size", QString("%1x%2").arg(m_w).arg(m_h),
                              "--fps", QString::number(m_fps)});
        m_poll.start(qMax(4, 500 / m_fps));
    }

    void stop() {
        m_poll.stop();
        if (m_proc) {   // sin esperar: plasmashell no debe pararse ni un momento
            QProcess *p = m_proc;
            m_proc = nullptr;
            p->disconnect(this);
            p->setParent(nullptr);
            QObject::connect(p, &QProcess::finished, p, &QObject::deleteLater);
            p->terminate();
            QTimer::singleShot(3000, p, [p] { p->kill(); });
        }
        unmap();
        if (!m_path.isEmpty()) QFile::remove(m_path);
        m_path.clear();
        m_seq = 0;
    }

    void unmap() {
        m_map.reset();
        m_mem = nullptr;
    }

    bool map() {
        if (m_mem) return true;
        const size_t want = size_t(kHeader) + 2 * size_t(m_w) * m_h * 4;
        const int fd = open(QFile::encodeName(m_path).constData(), O_RDWR);
        if (fd < 0) return false;
        struct stat st {};
        if (fstat(fd, &st) != 0 || size_t(st.st_size) < want) { close(fd); return false; }
        void *p = mmap(nullptr, want, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
        close(fd);
        if (p == MAP_FAILED) return false;
        m_map.reset(new Mapping{static_cast<uchar *>(p), want});
        m_mem = m_map->mem;
        writeFlags();
        return true;
    }

    template <typename T> std::atomic<T> *at(int off) const { return reinterpret_cast<std::atomic<T> *>(m_mem + off); }

    void writeFlags() {
        if (!m_mem) return;
        float x = float(m_mouse.x()), y = float(m_mouse.y());
        uint32_t bx, by;
        std::memcpy(&bx, &x, 4);
        std::memcpy(&by, &y, 4);
        at<uint32_t>(kMouseX)->store(bx);
        at<uint32_t>(kMouseY)->store(by);
        at<uint32_t>(kFlags)->store((m_paused ? 1u : 0u) | (m_over ? 2u : 0u));
    }

    void poll() {
        if (!map()) return;
        at<uint64_t>(kBeat)->fetch_add(1);
        const uint32_t status = at<uint32_t>(kStatus)->load();
        if (status == 2) {
            m_lastMessage = QString::fromUtf8(reinterpret_cast<const char *>(m_mem + kMessage));
            setError(m_lastMessage);
            return;
        }
        const uint64_t seq = at<uint64_t>(kSeq)->load();
        if (seq == m_seq) return;
        m_seq = seq;
        m_fresh = true;
        m_crashes = 0;
        if (!m_showing) { m_showing = true; emit showingChanged(); }
        setError(QString());
        update();
    }

    void setError(const QString &e) { if (e != m_error) { m_error = e; emit errorChanged(); } }

    QString m_scene, m_cli, m_path, m_error, m_lastMessage;
    int m_fps = 30, m_w = 0, m_h = 0, m_crashes = 0;
    double m_quality = 1.0;
    bool m_paused = false, m_over = false, m_showing = false, m_fresh = false;
    QPointF m_mouse;
    QPointer<QQuickWindow> m_window;
    QProcess *m_proc = nullptr;
    QTimer m_restart, m_poll;
    std::shared_ptr<Mapping> m_map;
    uchar *m_mem = nullptr;
    uint64_t m_seq = 0;
};

class NekoWallEscenaPlugin : public QQmlExtensionPlugin {
    Q_OBJECT
    Q_PLUGIN_METADATA(IID QQmlExtensionInterface_iid)
public:
    void registerTypes(const char *uri) override { qmlRegisterType<NekoScene>(uri, 1, 0, "NekoScene"); }
};

#include "escena.moc"
