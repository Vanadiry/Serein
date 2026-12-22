import { mount } from "svelte";
import SearchPage from "./SearchPage.svelte";

function start() {
  mount(SearchPage, {
    target: document.getElementById("view")
  });
}

window.wb.getI18nReady().then(start);
