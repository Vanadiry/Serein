import { mount } from "svelte";
import SettingsPage from "./SettingsPage.svelte";

function start() {
  mount(SettingsPage, {
    target: document.getElementById("view")
  });
}

window.wb.getI18nReady().then(start);
