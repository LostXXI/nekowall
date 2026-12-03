// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

#include "puente.h"

#include <QApplication>
#include <QCursor>
#include <QFileInfo>
#include <QIcon>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLibrary>
#include <QQmlApplicationEngine>
#include <QQmlComponent>
#include <QQmlContext>
#include <QQmlPropertyMap>
#include <QQuickWindow>
#include <QRegion>
#include <QScreen>
#include <QSettings>
#include <cstdio>
#include <cstdlib>
#include <cstring>

// Funciones de Go (qml.go).
extern "C" char *nkCall(char *json);
extern "C" void nkRun(uintptr_t id);
extern "C" void nkEvent(char *name);

static QApplication *app;
static QQmlApplicationEngine *engine;
static QObject *bridge;

static char *copy(const QByteArray &b) { return strdup(b.constData()); }

static void event(const char *name) { nkEvent(const_cast<char *>(name)); }

// Cómo llama QML a Go sin necesitar moc: escribe la petición en «Native.call» y lee ahí mismo la respuesta.
class Native : public QQmlPropertyMap
{
public:
    explicit Native(QObject *parent) : QQmlPropertyMap(this, parent) {}

protected:
    QVariant updateValue(const QString &, const QVariant &input) override
    {
        QByteArray in = input.toString().toUtf8();
        char *out = nkCall(in.data());
        const QString r = QString::fromUtf8(out);
        free(out);
        return r;
    }
};

// Desenfoque de KWin (KWindowEffects). Se busca al ejecutar: si no está KF6WindowSystem, no hay cristal y ya está, sin
// necesitar sus cabeceras para compilar.
static bool blurAvailable()
{
    using F = bool (*)(int);
    static auto f = F(QLibrary::resolve(QStringLiteral("KF6WindowSystem"), 6, "_ZN14KWindowEffects17isEffectAvailableENS_6EffectE"));
    return f && f(7);   // KWindowEffects::BlurBehind
}

extern "C" void nk_blur_behind(void)
{
    using F = void (*)(QWindow *, bool, const QRegion &);
    static auto f = F(QLibrary::resolve(QStringLiteral("KF6WindowSystem"), 6, "_ZN14KWindowEffects16enableBlurBehindEP7QWindowbRK7QRegion"));
    if (auto *w = qobject_cast<QWindow *>(engine->rootObjects().value(0)); w && f)
        f(w, true, QRegion());
}

extern "C" void nk_init(int argc, char **argv)
{
    static int count = argc;   // Qt guarda la referencia
    app = new QApplication(count, argv);   // QApplication: el estilo Breeze (org.kde.desktop) usa QStyle
    app->setApplicationName(QStringLiteral("nekowall"));
    app->setOrganizationName(QStringLiteral("nekowall"));   // sin esto QSettings no lee ni guarda nada
    app->setApplicationDisplayName(QStringLiteral("NekoWall"));
    app->setDesktopFileName(QStringLiteral("nekowall"));
    app->setWindowIcon(QIcon::fromTheme(QStringLiteral("nekowall"), QIcon::fromTheme(QStringLiteral("preferences-desktop-wallpaper"))));
    QObject::connect(app, &QGuiApplication::screenAdded, app, [] { event("screens"); });
    QObject::connect(app, &QGuiApplication::screenRemoved, app, [] { event("screens"); });
}

extern "C" char *nk_info(void)
{
    QJsonArray screens;
    for (const QScreen *s : QGuiApplication::screens()) {
        const QSize px = s->size() * s->devicePixelRatio();
        screens << QJsonObject{{"name", s->name()}, {"primary", s == QGuiApplication::primaryScreen()},
                               {"width", px.width()}, {"height", px.height()}};
    }
    return copy(QJsonDocument(QJsonObject{{"platform", QGuiApplication::platformName()}, {"blur", blurAvailable()},
                                          {"screens", screens}}).toJson(QJsonDocument::Compact));
}

extern "C" int nk_cursor_screen(void)
{
    QScreen *s = QGuiApplication::screenAt(QCursor::pos());
    return s ? int(QGuiApplication::screens().indexOf(s)) : -1;
}

extern "C" char *nk_setting(const char *key)
{
    return copy(QJsonDocument(QJsonArray{QJsonValue::fromVariant(QSettings().value(QString::fromUtf8(key)))}).toJson(QJsonDocument::Compact));
}

extern "C" void nk_set_setting(const char *key, const char *json)
{
    QSettings().setValue(QString::fromUtf8(key), QJsonDocument::fromJson(json).array().first().toVariant());
}

static void startEngine()
{
    if (engine)
        return;
    engine = new QQmlApplicationEngine;
    auto *native = new Native(engine);
    native->insert(QStringLiteral("call"), QString());
    engine->rootContext()->setContextProperty(QStringLiteral("Native"), native);
}

extern "C" int nk_has_module(const char *path)
{
    startEngine();
    for (const QString &dir : engine->importPathList())
        if (QFileInfo::exists(dir + QLatin1Char('/') + QString::fromUtf8(path) + QStringLiteral("/qmldir")))
            return 1;
    return 0;
}

extern "C" int nk_load(const char *dir, const char *file)
{
    startEngine();
    const QString d = QString::fromUtf8(dir) + QLatin1Char('/');
    QQmlComponent c(engine, QUrl::fromLocalFile(d + QStringLiteral("Puente.qml")));
    bridge = c.create();
    if (!bridge) {
        std::fprintf(stderr, "%s\n", qPrintable(c.errorString()));
        return 0;
    }
    engine->rootContext()->setContextProperty(QStringLiteral("Bridge"), bridge);
    event("bridge");   // Go da los valores iniciales antes de que exista la ventana
    engine->load(QUrl::fromLocalFile(d + QString::fromUtf8(file)));
    if (engine->rootObjects().isEmpty())
        return 0;
    if (auto *w = qobject_cast<QQuickWindow *>(engine->rootObjects().first()))
        QObject::connect(w, &QQuickWindow::frameSwapped, w, [] { event("frame"); }, Qt::SingleShotConnection);
    return 1;
}

extern "C" void nk_send(const char *json)
{
    if (bridge)
        QMetaObject::invokeMethod(bridge, "receive", Q_ARG(QVariant, QString::fromUtf8(json)));
}

extern "C" void nk_invoke(const char *method)
{
    if (QObject *w = engine ? engine->rootObjects().value(0) : nullptr)
        QMetaObject::invokeMethod(w, method);
}

extern "C" int nk_exec(void) { return app->exec(); }

extern "C" void nk_post(uintptr_t id)
{
    QMetaObject::invokeMethod(app, [id] { nkRun(id); }, Qt::QueuedConnection);
}
