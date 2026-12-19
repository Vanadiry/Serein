import { mount } from "svelte";
import IndexPage from "./IndexPage.svelte";

function start() {
    mount(IndexPage, {
        target: document.getElementById("view")
    });
}

if (window.i18nReady && typeof window.i18nReady.then === "function") {
    window.i18nReady.then(start);
} else {
    start();
}
