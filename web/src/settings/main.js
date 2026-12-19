import { mount } from "svelte";
import SettingsPage from "./SettingsPage.svelte";

function start() {
    mount(SettingsPage, {
        target: document.getElementById("view")
    });
}

if (window.i18nReady && typeof window.i18nReady.then === "function") {
    window.i18nReady.then(start);
} else {
    start();
}
