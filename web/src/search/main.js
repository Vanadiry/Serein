import { mount } from "svelte";
import SearchPage from "./SearchPage.svelte";

function start() {
    mount(SearchPage, {
        target: document.getElementById("view")
    });
}

if (window.i18nReady && typeof window.i18nReady.then === "function") {
    window.i18nReady.then(start);
} else {
    start();
}
