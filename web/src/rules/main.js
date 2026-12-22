import { mount } from "svelte";
import RulesPage from "./RulesPage.svelte";

function start() {
  mount(RulesPage, {
    target: document.getElementById("view")
  });
}

window.wb.getI18nReady().then(start);
