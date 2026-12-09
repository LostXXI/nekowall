// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Fondo de Plasma «WLSelector · Escena»: una escena de Wallpaper Engine en vivo. La dibuja `wlselector _scene` (lo lanza el
// módulo WLScene) y se para según las reglas de WLSelector: ventana maximizada, activa o visible, y batería baja.
import QtQuick
import org.kde.plasma.plasmoid
import org.kde.taskmanager as TaskManager
import org.kde.plasma.plasma5support as P5Support
import "escena"

WallpaperItem {
    id: root
    readonly property int pauseMode: root.configuration.PauseMode
    readonly property bool lowBattery: root.configuration.BatteryPausesVideo && power.onBattery
                                       && power.percent <= root.configuration.PauseBatteryLevel

    // ¿Hay ventanas que tapen el escritorio en esta pantalla?
    TaskManager.VirtualDesktopInfo { id: desktopInfo }
    TaskManager.ActivityInfo { id: activityInfo }
    TaskManager.TasksModel {
        id: tasks
        filterByVirtualDesktop: true
        filterByActivity: true
        filterByScreen: !!root.parent?.screenGeometry
        filterHidden: true
        filterMinimized: true
        virtualDesktop: desktopInfo.currentDesktop
        activity: activityInfo.currentActivity
        screenGeometry: root.parent?.screenGeometry ?? Qt.rect(0, 0, 0, 0)   // la de esta pantalla, según Plasma
        groupMode: TaskManager.TasksModel.GroupDisabled
    }
    property int tasksVersion: 0
    Connections {
        target: tasks
        function onDataChanged() { root.tasksVersion++ }
        function onRowsInserted() { root.tasksVersion++ }
        function onRowsRemoved() { root.tasksVersion++ }
        function onModelReset() { root.tasksVersion++ }
    }
    readonly property bool covered: {
        root.tasksVersion
        if (pauseMode === 3) return false
        for (let i = 0; i < tasks.count; i++) {
            const ix = tasks.index(i, 0)
            if (pauseMode === 2) return true
            const active = tasks.data(ix, TaskManager.AbstractTasksModel.IsActive)
            if (pauseMode === 1 && active) return true
            if (pauseMode === 0 && (tasks.data(ix, TaskManager.AbstractTasksModel.IsMaximized)
                                    || tasks.data(ix, TaskManager.AbstractTasksModel.IsFullScreen))) return true
        }
        return false
    }

    // Batería
    P5Support.DataSource {
        id: power
        engine: "powermanagement"
        connectedSources: ["Battery", "AC Adapter"]
        readonly property bool onBattery: !!(data["Battery"] && data["Battery"]["Has Battery"]
                                             && data["AC Adapter"] && !data["AC Adapter"]["Plugged in"])
        readonly property int percent: data["Battery"] ? (data["Battery"]["Percent"] || 100) : 100
    }

    Rectangle { anchors.fill: parent; color: "black" }

    WLScene {
        id: scene
        anchors.fill: parent
        scene: root.configuration.Scene
        cli: root.configuration.Cli
        fps: root.configuration.Fps
        quality: root.configuration.Quality
        paused: root.covered || root.lowBattery
        opacity: showing ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: 400 } }
    }

    Text {
        anchors.centerIn: parent
        width: parent.width * 0.6
        visible: scene.error !== "" && !scene.showing
        wrapMode: Text.Wrap
        horizontalAlignment: Text.AlignHCenter
        color: "white"
        text: "WLSelector no pudo dibujar la escena: " + scene.error
    }
}
