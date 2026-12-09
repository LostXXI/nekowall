// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
//
// Módulo QML «WLSelectorEscena» del fondo de Plasma «WLSelector · Escena»: muestra una escena de Wallpaper Engine que
// dibuja en vivo `wlselector _scene`. Ese proceso deja cada fotograma en memoria compartida (ver internal/scene/live.go);
// aquí se sube a la gráfica tal cual, y se le cuentan el ratón y si debe pararse.

#include <QDBusConnection>
#include <QDBusMessage>
#include <QDBusPendingCall>
#include <QDir>
#include <QFile>
#include <QImage>
#include <QPointer>
#include <QProcess>
#include <QQmlExtensionPlugin>
#include <QQuickItem>
#include <QQuickWindow>
#include <QSGSimpleTextureNode>
#include <QScreen>
#include <QSet>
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
constexpr int kReady = 12, kSeq = 16, kMouseX = 28, kMouseY = 32, kFlags = 36, kBeat = 40, kStatus = 48, kPresses = 56,
              kMessage = 64;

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

// CursorHub sabe dónde está el ratón en todo el escritorio, también encima de las ventanas (para el paralaje y los
// efectos que lo siguen, como en X11). En Wayland ningún programa puede leerlo, salvo el compositor: mientras haya
// alguna escena puesta, KWin lleva cargado un script de WLSelector que se lo cuenta por D-Bus (como mucho 30 veces por
// segundo, y solo cuando se mueve). Se carga en marcha, sin tocar la configuración de KWin, y se quita con la última
// escena. Uno para todo plasmashell (todas las pantallas).
class CursorHub : public QObject {
    Q_OBJECT
    Q_CLASSINFO("D-Bus Interface", "org.wlselector.Escena")
public:
    static CursorHub *self() {
        static CursorHub *hub = new CursorHub;   // vive lo que plasmashell
        return hub;
    }
    void join(QObject *o) {
        if (m_users.contains(o)) return;
        m_users.insert(o);
        if (m_users.size() == 1) load();
    }
    void leave(QObject *o) {
        if (m_users.remove(o) && m_users.isEmpty()) unload();
    }

signals:
    void moved(QPoint global);

public slots:
    // Move lo llama el script de KWin con «x,y» (en texto: callDBus de KWin falla con algunos tipos de número).
    Q_SCRIPTABLE void Move(const QString &xy) {
        const QStringList p = xy.split(QLatin1Char(','));
        bool okx = false, oky = false;
        const int x = p.value(0).toInt(&okx), y = p.value(1).toInt(&oky);
        if (p.size() == 2 && okx && oky) emit moved(QPoint(x, y));
    }

private:
    static constexpr const char *kService = "org.wlselector.Escena", *kScript = "wlselector-raton";

    // El script: se pone al cargar en la posición del momento y después avisa al moverse, agrupando los movimientos de
    // cada 33 ms (QTimer existe en los scripts de KWin desde 5.22.4; si no, avisa en cada movimiento).
    static QByteArray script() {
        return QByteArrayLiteral(
            "// WLSelector: le cuenta al fondo de escenas dónde está el ratón (lo carga y lo quita el propio fondo).\n"
            "var pos = '', sent = '', timer = null;\n"
            "function send() {\n"
            "    if (pos === sent) return;\n"
            "    sent = pos;\n"
            "    callDBus('org.wlselector.Escena', '/Cursor', 'org.wlselector.Escena', 'Move', sent);\n"
            "}\n"
            "function read() { var p = workspace.cursorPos; pos = Math.round(p.x) + ',' + Math.round(p.y); }\n"
            "try {\n"
            "    timer = new QTimer();\n"
            "    timer.interval = 33;\n"
            "    timer.singleShot = true;\n"
            "    timer.timeout.connect(send);\n"
            "} catch (e) {\n"
            "    timer = null;\n"
            "}\n"
            "workspace.cursorPosChanged.connect(function () {\n"
            "    read();\n"
            "    if (timer === null) send(); else if (!timer.active) timer.start();\n"
            "});\n"
            "read();\n"
            "send();\n");
    }

    static void kwin(const QString &method, const QVariantList &args) {
        QDBusMessage m = QDBusMessage::createMethodCall(QStringLiteral("org.kde.KWin"), QStringLiteral("/Scripting"),
                                                        QStringLiteral("org.kde.kwin.Scripting"), method);
        m.setArguments(args);
        QDBusConnection::sessionBus().asyncCall(m);   // sin esperar: plasmashell no debe pararse ni un momento
    }

    void load() {
        QDBusConnection bus = QDBusConnection::sessionBus();
        if (!bus.isConnected()) return;
        bus.registerObject(QStringLiteral("/Cursor"), this, QDBusConnection::ExportScriptableSlots);
        bus.registerService(QString::fromLatin1(kService));
        const QString dir = QStandardPaths::writableLocation(QStandardPaths::RuntimeLocation) + "/wlselector";
        QDir().mkpath(dir);
        QFile f(dir + "/raton-kwin.js");
        if (!f.open(QIODevice::WriteOnly | QIODevice::Truncate) || f.write(script()) < 0) return;
        f.close();
        // Por orden (KWin los atiende uno tras otro): fuera el que quedara de antes (si plasmashell se cerró de golpe),
        // dentro el de ahora y a correr.
        kwin(QStringLiteral("unloadScript"), {QString::fromLatin1(kScript)});
        kwin(QStringLiteral("loadScript"), {f.fileName(), QString::fromLatin1(kScript)});
        kwin(QStringLiteral("start"), {});
    }

    void unload() {
        kwin(QStringLiteral("unloadScript"), {QString::fromLatin1(kScript)});
        QDBusConnection bus = QDBusConnection::sessionBus();
        bus.unregisterService(QString::fromLatin1(kService));
        bus.unregisterObject(QStringLiteral("/Cursor"));
    }

    QSet<QObject *> m_users;
};

class WLScene : public QQuickItem {
    Q_OBJECT
    Q_PROPERTY(QString scene READ scene WRITE setScene NOTIFY sceneChanged)
    Q_PROPERTY(QString cli READ cli WRITE setCli NOTIFY cliChanged)
    Q_PROPERTY(int fps READ fps WRITE setFps NOTIFY fpsChanged)
    Q_PROPERTY(double quality READ quality WRITE setQuality NOTIFY qualityChanged)
    Q_PROPERTY(bool paused READ paused WRITE setPaused NOTIFY pausedChanged)
    Q_PROPERTY(bool showing READ showing NOTIFY showingChanged)   // ya llegó algún fotograma
    Q_PROPERTY(QString error READ error NOTIFY errorChanged)

public:
    WLScene() {
        setFlag(ItemHasContents, true);
        setAcceptHoverEvents(true);
        setAcceptedMouseButtons(Qt::NoButton);   // los clics siguen siendo del escritorio
        m_restart.setSingleShot(true);
        m_restart.setInterval(300);
        connect(&m_restart, &QTimer::timeout, this, &WLScene::start);
        connect(&m_poll, &QTimer::timeout, this, &WLScene::poll);
        connect(CursorHub::self(), &CursorHub::moved, this, &WLScene::cursorAt);
    }
    ~WLScene() override {
        CursorHub::self()->leave(this);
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
            const auto *pe = static_cast<QSinglePointEvent *>(e);
            const QPointF p = mapFromScene(pe->scenePosition());
            const bool inside = p.x() >= 0 && p.y() >= 0 && p.x() < width() && p.y() < height();
            if (inside) m_mouse = QPointF(p.x() / qMax(1.0, width()), p.y() / qMax(1.0, height()));
            // el botón izquierdo, para los botones y menús que traen algunas escenas (se cuentan las pulsaciones:
            // un clic más rápido que un fotograma no se pierde)
            if (e->type() == QEvent::MouseButtonPress && pe->button() == Qt::LeftButton && inside && !m_down) {
                m_down = true;
                ++m_presses;
            } else if (e->type() == QEvent::MouseButtonRelease && pe->button() == Qt::LeftButton) {
                m_down = false;
            }
            if (e->type() == QEvent::MouseButtonPress || e->type() == QEvent::MouseButtonRelease) {
                writeFlags();
            }
            if (inside || m_over != inside) {
                m_over = inside;
                writeFlags();
            }
            break;
        }
        case QEvent::Leave:
            if (m_over || m_down) {
                m_over = m_down = false;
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

    // cursorAt es el ratón según KWin, en coordenadas de todo el escritorio: cuenta si está en la pantalla de este fondo.
    // Sobre el escritorio manda lo que llega aquí (los eventos de la ventana); encima de una ventana, esto.
    void cursorAt(QPoint g) {
        const QScreen *screen = window() ? window()->screen() : nullptr;
        if (!screen) return;
        const QRect r = screen->geometry();
        const bool here = r.contains(g);
        if (here && !m_over) {
            m_mouse = QPointF((g.x() - r.x() + 0.5) / qMax(1, r.width()), (g.y() - r.y() + 0.5) / qMax(1, r.height()));
        }
        if (here || here != m_seen) {
            m_seen = here;
            writeFlags();
        }
    }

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
        const QString dir = QStandardPaths::writableLocation(QStandardPaths::RuntimeLocation) + "/wlselector";
        QDir().mkpath(dir);
        m_path = dir + "/escena-" + QUuid::createUuid().toString(QUuid::Id128) + ".shm";
        m_proc = new QProcess(this);
        m_proc->setProcessChannelMode(QProcess::ForwardedChannels);
        connect(m_proc, &QProcess::finished, this, [this](int code, QProcess::ExitStatus) {
            setError(m_lastMessage.isEmpty() ? QStringLiteral("el dibujado de la escena terminó (código %1)").arg(code) : m_lastMessage);
            if (++m_crashes < 5) QTimer::singleShot(3000 * m_crashes, this, &WLScene::start);
        });
        m_proc->start(m_cli, {"_scene", m_scene, "--shm", m_path, "--size", QString("%1x%2").arg(m_w).arg(m_h),
                              "--fps", QString::number(m_fps)});
        m_poll.start(qMax(4, 500 / m_fps));
        CursorHub::self()->join(this);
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
        at<uint32_t>(kPresses)->store(m_presses);
        // bit 3: en esta pantalla, pero encima de una ventana (vale para el paralaje, no para los clics)
        at<uint32_t>(kFlags)->store((m_paused ? 1u : 0u) | (m_over ? 2u : 0u) | (m_down ? 4u : 0u) |
                                    (m_seen && !m_over ? 8u : 0u));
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
    bool m_paused = false, m_over = false, m_showing = false, m_fresh = false, m_down = false, m_seen = false;
    uint32_t m_presses = 0;
    QPointF m_mouse;
    QPointer<QQuickWindow> m_window;
    QProcess *m_proc = nullptr;
    QTimer m_restart, m_poll;
    std::shared_ptr<Mapping> m_map;
    uchar *m_mem = nullptr;
    uint64_t m_seq = 0;
};

class WLSelectorEscenaPlugin : public QQmlExtensionPlugin {
    Q_OBJECT
    Q_PLUGIN_METADATA(IID QQmlExtensionInterface_iid)
public:
    void registerTypes(const char *uri) override { qmlRegisterType<WLScene>(uri, 1, 0, "WLScene"); }
};

#include "escena.moc"
