import { mount } from "svelte";
import RulesPage from "./RulesPage.svelte";

function start() {
    mount(RulesPage, {
        target: document.getElementById("view")
    });
}

if (window.i18nReady && typeof window.i18nReady.then === "function") {
    window.i18nReady.then(start);
} else {
    start();
}
