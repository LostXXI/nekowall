// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

#include "puente.h"

#include <QAbstractListModel>
#include <QBuffer>
#include <QApplication>
#include <QClipboard>
#include <QCollator>
#include <QCursor>
#include <QFile>
#include <QFileInfo>
#include <QFontDatabase>
#include <QFontMetrics>
#include <QIcon>
#include <QImageReader>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLibrary>
#include <QLocale>
#include <QMimeData>
#include <QMimeDatabase>
#include <QNetworkAccessManager>
#include <QNetworkDiskCache>
#include <QPalette>
#include <QQmlApplicationEngine>
#include <QQmlComponent>
#include <QQmlContext>
#include <QQmlNetworkAccessManagerFactory>
#include <QQmlPropertyMap>
#include <QQuickImageProvider>
#include <QQuickStyle>
#include <QQuickWindow>
#include <QRegion>
#include <QScreen>
#include <QSettings>
#include <QStyleHints>
#include <algorithm>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <numeric>

// Funciones de Go (qml.go).
extern "C" char *nkCall(char *json);
extern "C" void nkRun(uintptr_t id);
extern "C" void nkEvent(char *name);
extern "C" unsigned char *nkImage(char *id, int *width, int *height);   // ARGB32 premultiplicado; nullptr si no hay

static QGuiApplication *app;
static QQmlApplicationEngine *engine;

static char *copy(const QByteArray &b) { return strdup(b.constData()); }
static char *copy(const QJsonArray &a) { return copy(QJsonDocument(a).toJson(QJsonDocument::Compact)); }
static char *copy(const QJsonObject &o) { return copy(QJsonDocument(o).toJson(QJsonDocument::Compact)); }
static QJsonArray list(const char *json) { return QJsonDocument::fromJson(json).array(); }
static QString text(const char *s) { return QString::fromUtf8(s); }
static void event(const char *name) { nkEvent(const_cast<char *>(name)); }

// ── Programa ────────────────────────────────────────────────────────────────

extern "C" void nk_settings_home(const char *dir)
{
    QSettings::setPath(QSettings::NativeFormat, QSettings::UserScope, QString::fromUtf8(dir));
    QSettings::setPath(QSettings::IniFormat, QSettings::UserScope, QString::fromUtf8(dir));
}

extern "C" void nk_init(int argc, char **argv, int widgets)
{
    static int count = argc;   // Qt guarda la referencia
    // QApplication: el estilo Breeze (org.kde.desktop) usa QStyle. Sin controles (el selector) sobra, y cargarlo retrasa la apertura.
    app = widgets ? new QApplication(count, argv) : new QGuiApplication(count, argv);
    app->setApplicationName(QStringLiteral("wlselector"));
    app->setOrganizationName(QStringLiteral("wlselector"));   // sin esto QSettings no lee ni guarda nada
    app->setApplicationDisplayName(QStringLiteral("WLSelector"));
    app->setDesktopFileName(QStringLiteral("wlselector"));
    if (widgets)
        app->setWindowIcon(QIcon::fromTheme(QStringLiteral("wlselector"), QIcon::fromTheme(QStringLiteral("preferences-desktop-wallpaper"))));
    QObject::connect(app, &QGuiApplication::screenAdded, app, [] { event("screens"); });
    QObject::connect(app, &QGuiApplication::screenRemoved, app, [] { event("screens"); });
    if (QScreen *s = QGuiApplication::primaryScreen()) {
        QObject::connect(s, &QScreen::virtualGeometryChanged, app, [] { event("geometry"); });
        QObject::connect(s, &QScreen::availableGeometryChanged, app, [] { event("geometry"); });
    }
}

extern "C" int nk_exec(void)
{
    const int code = app->exec();
    // Qt guarda en disco los programas de la gráfica que ha compilado al destruir la ventana. Si el proceso terminara sin más,
    // los compilaría otra vez en cada apertura, en plena animación.
    for (QWindow *w : QGuiApplication::topLevelWindows())
        w->hide();
    delete engine;
    engine = nullptr;
    return code;
}

extern "C" void nk_post(uintptr_t id)
{
    QMetaObject::invokeMethod(app, [id] { nkRun(id); }, Qt::QueuedConnection);
}

// ── Lo que solo sabe Qt ─────────────────────────────────────────────────────

// Desenfoque de KWin (KWindowEffects). Se busca al ejecutar: si no está KF6WindowSystem, no hay cristal y ya está, sin
// necesitar sus cabeceras para compilar.
static QFunctionPointer windowEffect(const char *symbol) { return QLibrary::resolve(QStringLiteral("KF6WindowSystem"), 6, symbol); }

extern "C" char *nk_info(void)
{
    static auto available = reinterpret_cast<bool (*)(int)>(windowEffect("_ZN14KWindowEffects17isEffectAvailableENS_6EffectE"));
    QJsonArray screens;
    for (const QScreen *s : QGuiApplication::screens()) {
        const QSize px = s->size() * s->devicePixelRatio();
        screens << QJsonObject{{"name", s->name()}, {"primary", s == QGuiApplication::primaryScreen()},
                               {"width", px.width()}, {"height", px.height()}};
    }
    const QScreen *main = QGuiApplication::primaryScreen();
    const QRect all = main ? main->virtualGeometry() : QRect(), free = main ? main->availableGeometry() : QRect();
    return copy(QJsonObject{
        {"platform", QGuiApplication::platformName()},
        {"dpi", main ? main->logicalDotsPerInch() : 96},
        {"all", QJsonArray{all.x(), all.y(), all.width(), all.height()}},
        {"available", QJsonArray{free.x(), free.y(), free.width(), free.height()}},
        {"blur", available && available(7)},   // KWindowEffects::BlurBehind
        {"lightAsked", QGuiApplication::styleHints()->colorScheme() == Qt::ColorScheme::Light},
        {"darkPalette", QGuiApplication::palette().color(QPalette::Window).lightness() < 128},
        {"screens", screens}});
}

extern "C" int nk_cursor_screen(void)
{
    QScreen *s = QGuiApplication::screenAt(QCursor::pos());
    return s ? int(QGuiApplication::screens().indexOf(s)) : -1;
}

extern "C" char *nk_clipboard(void) { return copy(QGuiApplication::clipboard()->text().toUtf8()); }

extern "C" int nk_trash(const char *path) { return QFile::moveToTrash(text(path)); }

extern "C" int nk_render_icon(const void *data, int64_t len, const char *format, const char *out, int size)
{
    QByteArray bytes(static_cast<const char *>(data), len);
    QBuffer buffer(&bytes);
    QImageReader reader(&buffer, QByteArray(format));
    QSize s = reader.size();   // en SVG, el tamaño que dice el dibujo
    if (!s.isValid() || s.isEmpty())
        s = QSize(size, size);
    // Cabe en size×size; los SVG se dibujan a ese tamaño (nítidos), las imágenes pequeñas no se agrandan.
    if (s.width() > size || s.height() > size || qstrcmp(format, "svg") == 0)
        s.scale(size, size, Qt::KeepAspectRatio);
    reader.setScaledSize(s);
    const QImage image = reader.read();
    return !image.isNull() && image.save(text(out), "PNG");
}

extern "C" char *nk_setting(const char *key)
{
    return copy(QJsonObject{{"value", QJsonValue::fromVariant(QSettings().value(text(key)))}});
}

extern "C" void nk_set_setting(const char *key, const char *json) { QSettings().setValue(text(key), list(json).first().toVariant()); }

extern "C" char *nk_files(const char *paths)
{
    static QMimeDatabase db;
    static const QList<QByteArray> images = QImageReader::supportedMimeTypes();
    QJsonArray out;
    for (const QJsonValue &v : list(paths)) {
        const QFileInfo f(v.toString());
        const QMimeType m = f.isDir() ? db.mimeTypeForName(QStringLiteral("inode/directory")) : db.mimeTypeForFile(f);
        out << QJsonObject{{"mime", m.name()}, {"icon", m.iconName()}, {"generic", m.genericIconName()}, {"image", images.contains(m.name().toLatin1())}};
    }
    return copy(out);
}

extern "C" char *nk_mime(const char *name)
{
    const QMimeType m = QMimeDatabase().mimeTypeForName(text(name));
    return copy(QJsonObject{{"comment", m.comment()}, {"ancestors", QJsonArray::fromStringList(m.allAncestors())}});
}

extern "C" char *nk_ranks(const char *texts)
{
    QCollator coll;
    coll.setNumericMode(true);
    coll.setCaseSensitivity(Qt::CaseInsensitive);
    const QJsonArray in = list(texts);
    QList<int> order(in.size());
    std::iota(order.begin(), order.end(), 0);
    auto cmp = [&](int a, int b) { return coll.compare(in[a].toString(), in[b].toString()); };
    std::stable_sort(order.begin(), order.end(), [&](int a, int b) { return cmp(a, b) < 0; });
    QList<int> rank(in.size());
    for (int i = 1, r = 0; i < order.size(); ++i)
        rank[order[i]] = r += cmp(order[i - 1], order[i]) != 0;   // los iguales comparten puesto
    QJsonArray out;
    for (int r : rank)
        out << r;
    return copy(out);
}

extern "C" char *nk_describe(int64_t size, int64_t modified, int64_t accessed)
{
    const QLocale l;
    auto date = [&](int64_t t) { return l.toString(QDateTime::fromSecsSinceEpoch(t), QLocale::LongFormat); };
    return copy(QJsonObject{{"size", QStringLiteral("%1 (%2 bytes)").arg(l.formattedDataSize(size), l.toString(qlonglong(size)))},
                            {"modified", date(modified)}, {"accessed", date(accessed)}});
}

static QFont parseFont(const char *s)
{
    QFont f = QGuiApplication::font();
    if (*s)
        f.fromString(text(s));
    return f;
}

extern "C" char *nk_font(const char *font, const char *family, int size)
{
    QFont f = parseFont(font);
    if (*family)
        f.setFamily(text(family));
    if (size > 0)
        f.setPointSize(size);
    const QFontMetrics m(f);
    return copy(QJsonObject{{"text", f.toString()}, {"family", f.family()}, {"size", f.pointSize()},
                            {"average", m.averageCharWidth()}, {"line", m.lineSpacing()}});
}

extern "C" char *nk_fonts(void) { return copy(QJsonArray::fromStringList(QFontDatabase::families())); }

extern "C" char *nk_ini(const char *file)
{
    QSettings s(text(file), QSettings::IniFormat);
    QJsonObject values;
    for (const QString &k : s.allKeys()) {
        const QVariant v = s.value(k);
        switch (v.typeId()) {
        case QMetaType::QSize: values[k] = QJsonArray{v.toSize().width(), v.toSize().height()}; break;
        case QMetaType::QPoint: values[k] = QJsonArray{v.toPoint().x(), v.toPoint().y()}; break;
        case QMetaType::QStringList:
        case QMetaType::QVariantList: values[k] = QJsonArray::fromStringList(v.toStringList()); break;
        default: values[k] = v.toString();
        }
    }
    return copy(QJsonObject{{"groups", QJsonArray::fromStringList(s.childGroups())}, {"values", values}});
}

extern "C" void nk_ini_write(const char *file, int clear, const char *values)
{
    QSettings s(text(file), QSettings::IniFormat);
    if (clear)
        s.clear();
    for (const QJsonValue &e : list(values)) {
        const QString type = e[1].toString();
        const QJsonValue v = e[2];
        s.setValue(e[0].toString(), type == QStringLiteral("size") ? QVariant(QSize(v[0].toInt(), v[1].toInt()))
                                  : type == QStringLiteral("point") ? QVariant(QPoint(v[0].toInt(), v[1].toInt()))
                                  : type == QStringLiteral("texts") ? QVariant(v.toVariant().toStringList())
                                  : type == QStringLiteral("int") ? QVariant(v.toInt()) : v.toVariant());
    }
}

extern "C" void nk_copy_text(const char *t) { QGuiApplication::clipboard()->setText(text(t)); }
extern "C" void nk_clear_clipboard(void) { QGuiApplication::clipboard()->clear(); }

extern "C" void nk_copy_files(const char *urls, int cut)
{
    QList<QUrl> l;
    QByteArray gnome = cut ? "cut" : "copy";
    for (const QJsonValue &v : list(urls)) {
        l << QUrl::fromLocalFile(v.toString());
        gnome += '\n' + l.last().toEncoded();
    }
    auto *m = new QMimeData;
    m->setUrls(l);
    m->setData(QStringLiteral("x-special/gnome-copied-files"), gnome);
    m->setData(QStringLiteral("application/x-kde-cutselection"), cut ? "1" : "0");
    QGuiApplication::clipboard()->setMimeData(m);
}

extern "C" char *nk_copied_files(void)
{
    QJsonArray files;
    bool cut = false;
    if (const QMimeData *m = QGuiApplication::clipboard()->mimeData()) {
        const QByteArray gnome = m->data(QStringLiteral("x-special/gnome-copied-files"));
        cut = gnome.isEmpty() ? m->data(QStringLiteral("application/x-kde-cutselection")) == "1" : gnome.startsWith("cut");
        for (const QUrl &u : m->urls())
            if (u.isLocalFile())
                files << u.toLocalFile();
    }
    return copy(QJsonObject{{"files", files}, {"cut", cut}});
}

// ── Iconos del tema ─────────────────────────────────────────────────────────

extern "C" int nk_has_icon(const char *name) { return QIcon::hasThemeIcon(text(name)); }
extern "C" void nk_icon_theme(const char *name) { QIcon::setThemeName(text(name)); }
extern "C" char *nk_icon_paths(void) { return copy(QJsonArray::fromStringList(QIcon::themeSearchPaths())); }

// «image://icono/a|b|c»: el primero que tenga el tema; un solo nombre se busca también como GIO (que es como lo hace
// pcmanfm-qt): sus versiones más cortas («a-b-c», «a-b», «a») y después las -symbolic.
class ThemeIcons : public QQuickImageProvider
{
public:
    ThemeIcons() : QQuickImageProvider(Pixmap) {}
    QPixmap requestPixmap(const QString &idIn, QSize *size, const QSize &requested) override
    {
        const QString id = QUrl::fromPercentEncoding(idIn.toUtf8());   // «|» llega como %7C
        const int px = requested.width() > 0 ? requested.width() : 48;
        QIcon icon;
        if (QFileInfo(id).isAbsolute() && QFileInfo::exists(id)) {
            icon = QIcon(id);                                          // Icon= con ruta completa
        } else {
            QStringList names = id.split(QLatin1Char('|'), Qt::SkipEmptyParts);
            if (names.size() == 1) {
                for (qsizetype dash; (dash = names.last().lastIndexOf(QLatin1Char('-'))) > 0;)
                    names << names.last().left(dash);
                for (qsizetype i = 0, n = names.size(); i < n; ++i)
                    if (!names[i].endsWith(QStringLiteral("-symbolic")))
                        names << names[i] + QStringLiteral("-symbolic");
            }
            names << QStringLiteral("text-x-generic") << QStringLiteral("unknown") << QStringLiteral("application-x-executable");
            for (const QString &n : std::as_const(names))
                if (QIcon::hasThemeIcon(n)) {
                    icon = QIcon::fromTheme(n);
                    break;
                }
        }
        const QPixmap pm = icon.pixmap(px, px);
        if (size)
            *size = pm.size();
        return pm;
    }
};

// «image://dibujo/…»: imágenes que dibuja Go.
class GoImages : public QQuickImageProvider
{
public:
    GoImages() : QQuickImageProvider(Image) {}
    QImage requestImage(const QString &id, QSize *size, const QSize &) override
    {
        int w = 0, h = 0;
        QByteArray name = id.toUtf8();
        unsigned char *pix = nkImage(name.data(), &w, &h);
        const QImage img = pix ? QImage(pix, w, h, w * 4, QImage::Format_ARGB32_Premultiplied, free, pix) : QImage();
        if (size)
            *size = img.size();
        return img;
    }
};

// ── Aspecto ─────────────────────────────────────────────────────────────────

extern "C" void nk_style(const char *name) { QQuickStyle::setStyle(text(name)); }

extern "C" void nk_palette(const char *json)
{
    QPalette p;
    for (const QJsonValue &v : list(json))
        p.setColor(QPalette::ColorGroup(v[0].toInt()), QPalette::ColorRole(v[1].toInt()), QColor(v[2].toString()));
    QApplication::setPalette(p);   // QApplication: si no, su estilo la pisa al cargarse
}

// ── Objetos, listas y ventanas QML ──────────────────────────────────────────

// Cómo llama QML a Go sin necesitar moc: escribe la petición en «Native.call» y lee la respuesta en «NativeAnswer.text». Ese es
// un objeto de JavaScript corriente, que QML no vigila: si la respuesta estuviera en una propiedad, cualquier expresión que
// llamara a Go dependería de ella y se repetiría con cada llamada.
class Native : public QQmlPropertyMap
{
public:
    QJSValue answer;
    Native(QQmlEngine *e) : QQmlPropertyMap(this, e), answer(e->newObject()) { insert(QStringLiteral("call"), QString()); }

protected:
    QVariant updateValue(const QString &, const QVariant &input) override
    {
        QByteArray in = input.toString().toUtf8();
        char *out = nkCall(in.data());
        answer.setProperty(QStringLiteral("text"), text(out));
        free(out);
        return QString();
    }
};

class CachedNetwork : public QQmlNetworkAccessManagerFactory
{
public:
    QString dir;
    qint64 size = 0;
    QNetworkAccessManager *create(QObject *parent) override
    {
        auto *nam = new QNetworkAccessManager(parent);
        auto *cache = new QNetworkDiskCache(nam);
        cache->setCacheDirectory(dir);
        cache->setMaximumCacheSize(size);
        nam->setCache(cache);
        return nam;
    }
};

static QQmlApplicationEngine *qml()
{
    if (!engine) {
        engine = new QQmlApplicationEngine;
        auto *native = new Native(engine);
        engine->rootContext()->setContextProperty(QStringLiteral("Native"), native);
        engine->rootContext()->setContextProperty(QStringLiteral("NativeAnswer"), QVariant::fromValue(native->answer));
        // Versión de Qt con la que corre el programa (p. ej. «6.8.2»): Sombra.qml la usa para elegir cómo dibujar.
        engine->rootContext()->setContextProperty(QStringLiteral("QtVersion"), QString::fromLatin1(qVersion()));
    }
    return engine;
}

extern "C" int nk_has_module(const char *path)
{
    for (const QString &dir : qml()->importPathList())
        if (QFileInfo::exists(dir + QLatin1Char('/') + text(path) + QStringLiteral("/qmldir")))
            return 1;
    return 0;
}

extern "C" void nk_network_cache(const char *dir, int64_t bytes)
{
    static CachedNetwork f;
    f.dir = text(dir);
    f.size = bytes;
    qml()->setNetworkAccessManagerFactory(&f);
}

extern "C" void nk_context(const char *name, const char *json) { qml()->rootContext()->setContextProperty(text(name), list(json).first().toVariant()); }

extern "C" void *nk_object(const char *file)
{
    QQmlComponent c(qml(), QUrl::fromLocalFile(text(file)));
    QObject *o = c.create();
    if (!o)
        std::fprintf(stderr, "%s\n", qPrintable(c.errorString()));
    return o;
}

extern "C" void nk_expose(void *object, const char *name) { qml()->rootContext()->setContextProperty(text(name), static_cast<QObject *>(object)); }

extern "C" void nk_send(void *object, const char *json)
{
    QMetaObject::invokeMethod(static_cast<QObject *>(object), "receive", Q_ARG(QVariant, text(json)));
}

class Rows : public QAbstractListModel
{
public:
    QStringList roles;
    QList<QVariantMap> rows;

    int rowCount(const QModelIndex &parent = {}) const override { return parent.isValid() ? 0 : int(rows.size()); }
    QVariant data(const QModelIndex &i, int role) const override
    {
        return i.row() < rows.size() && role > Qt::UserRole ? rows[i.row()].value(roles.value(role - Qt::UserRole - 1)) : QVariant();
    }
    QHash<int, QByteArray> roleNames() const override
    {
        QHash<int, QByteArray> h;
        for (int i = 0; i < roles.size(); ++i)
            h[Qt::UserRole + 1 + i] = roles[i].toUtf8();
        return h;
    }
    static QList<QVariantMap> parse(const char *json)
    {
        QList<QVariantMap> out;
        for (const QJsonValue &v : list(json))
            out << v.toObject().toVariantMap();
        return out;
    }
    // Con el mismo número de filas solo se actualizan las que cambian: la vista no se rehace entera.
    void reset(const QList<QVariantMap> &fresh)
    {
        if (fresh.size() != rows.size()) {
            beginResetModel();
            rows = fresh;
            endResetModel();
            return;
        }
        for (int i = 0; i < rows.size(); ++i) {
            if (rows[i] != fresh[i]) {
                rows[i] = fresh[i];
                emit dataChanged(index(i), index(i));
            }
        }
    }
    void append(const QList<QVariantMap> &more)
    {
        if (more.isEmpty())
            return;
        beginInsertRows({}, int(rows.size()), int(rows.size() + more.size() - 1));
        rows << more;
        endInsertRows();
    }
};

extern "C" void *nk_model(const char *roles)
{
    auto *m = new Rows;
    for (const QJsonValue &v : list(roles))
        m->roles << v.toString();
    return m;
}

extern "C" void nk_attach_model(void *object, const char *property, void *model)
{
    static_cast<QObject *>(object)->setProperty(property, QVariant::fromValue<QObject *>(static_cast<Rows *>(model)));
}

extern "C" void nk_model_reset(void *model, const char *rows) { static_cast<Rows *>(model)->reset(Rows::parse(rows)); }
extern "C" void nk_model_append(void *model, const char *rows) { static_cast<Rows *>(model)->append(Rows::parse(rows)); }

extern "C" void nk_set_font(void *object, const char *property, const char *font)
{
    static_cast<QObject *>(object)->setProperty(property, parseFont(font));
}

extern "C" void nk_images(void)
{
    qml()->addImageProvider(QStringLiteral("icono"), new ThemeIcons);
    qml()->addImageProvider(QStringLiteral("dibujo"), new GoImages);
}

extern "C" void *nk_window(const char *file)
{
    const qsizetype before = qml()->rootObjects().size();
    engine->load(QUrl::fromLocalFile(text(file)));
    if (engine->rootObjects().size() == before)
        return nullptr;
    QObject *o = engine->rootObjects().last();
    if (auto *w = qobject_cast<QQuickWindow *>(o))
        QObject::connect(w, &QQuickWindow::frameSwapped, w, [] { event("frame"); }, Qt::SingleShotConnection);
    return o;
}

extern "C" void *nk_desktop_window(const char *file, void *model, const char *screen)
{
    QQmlComponent c(qml(), QUrl::fromLocalFile(text(file)));
    QObject *o = c.createWithInitialProperties({{QStringLiteral("dm"), QVariant::fromValue(static_cast<QObject *>(model))}});
    auto *w = qobject_cast<QQuickWindow *>(o);
    if (!w) {
        std::fprintf(stderr, "%s\n", qPrintable(c.errorString()));
        delete o;
        return nullptr;
    }
    for (QScreen *s : QGuiApplication::screens())
        if (s->name() == text(screen))
            w->setScreen(s);
    if (QGuiApplication::platformName() == QLatin1String("xcb")) {
        // Tipo «escritorio» (_NET_WM_WINDOW_TYPE_DESKTOP): propiedad que respeta el plugin xcb de Qt (NetWmType Desktop = 2).
        w->setProperty("_q_xcb_wm_window_type", 2);
        nk_window_cover(o, !*screen);
    }
    w->show();
    return o;
}

static QQuickWindow *win(void *w) { return qobject_cast<QQuickWindow *>(static_cast<QObject *>(w)); }
extern "C" uint32_t nk_window_id(void *window) { return uint32_t(win(window)->winId()); }
extern "C" void nk_window_cover(void *window, int all)
{
    win(window)->setGeometry(all ? QGuiApplication::primaryScreen()->virtualGeometry() : win(window)->screen()->availableGeometry());
}
extern "C" void nk_window_close(void *window) { static_cast<QObject *>(window)->deleteLater(); }

extern "C" void nk_window_call(void *window, const char *method) { QMetaObject::invokeMethod(static_cast<QObject *>(window), method); }

extern "C" void nk_blur_behind(void *window)
{
    static auto enable = reinterpret_cast<void (*)(QWindow *, bool, const QRegion &)>(windowEffect("_ZN14KWindowEffects16enableBlurBehindEP7QWindowbRK7QRegion"));
    if (auto *w = qobject_cast<QWindow *>(static_cast<QObject *>(window)); w && enable)
        enable(w, true, QRegion());
}
