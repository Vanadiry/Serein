import { mount } from "svelte";
import IndexPage from "./IndexPage.svelte";

function start() {
  mount(IndexPage, {
    target: document.getElementById("view")
  });
}

window.wb.getI18nReady().then(start);
