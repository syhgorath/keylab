/* KeyLab — içeriği açılırken verilen menü (sağ tık, menü tuşu ya da ⋯ düğmesi). Seçilen eylemin ne yapacağını çağıran bilir. */
import { $$, esc } from "../lib/util.js";

let el = null, back = null;
export function closeMenu() {
  if (!el) return;
  el.remove(); el = null;
}
// groups: [[{ act, label, hint, off, danger }]]; boş gruplar atlanır. Kapanınca odak from'a döner.
export function openMenu({ x, y, title, groups, from, onPick }) {
  closeMenu();
  const list = groups.filter(g => g.length);
  if (!list.length) return;
  el = document.createElement("div");
  el.className = "ctx pop-menu open";
  el.setAttribute("role", "menu"); el.setAttribute("aria-label", title);
  el.innerHTML = `<div class="ctx-head">${esc(title)}</div>${list.map(g => g.map(i => `<button type="button" role="menuitem" data-act="${esc(i.act)}"${i.off ? ' aria-disabled="true"' : ""}${i.danger ? ' class="destructive"' : ""}><span>${esc(i.label)}</span>${i.hint ? `<small>${esc(i.hint)}</small>` : ""}</button>`).join("")).join("<hr>")}`;
  document.body.append(el);
  back = from;
  const r = el.getBoundingClientRect();
  el.style.left = Math.max(8, Math.min(x, innerWidth - r.width - 8)) + "px";
  el.style.top = Math.max(8, Math.min(y, innerHeight - r.height - 8)) + "px";
  el.addEventListener("click", e => {
    const b = e.target.closest("[data-act]");
    if (!b || b.getAttribute("aria-disabled")) return;
    closeMenu(); onPick(b.dataset.act);
  });
  el.addEventListener("contextmenu", e => e.preventDefault());
  el.addEventListener("keydown", e => {
    const items = $$("button", el), i = items.indexOf(document.activeElement), to = { ArrowDown: (i + 1) % items.length, ArrowUp: (i - 1 + items.length) % items.length, Home: 0, End: items.length - 1 }[e.key];
    if (to !== undefined) { e.preventDefault(); items[to].focus(); }
    if (e.key === "Tab" || e.key === "Escape") { e.preventDefault(); e.stopPropagation(); closeMenu(); if (back && back.isConnected) back.focus(); }
  });
  el.querySelector("button").focus();
}
document.addEventListener("pointerdown", e => { if (el && !el.contains(e.target)) closeMenu(); });
document.addEventListener("scroll", e => { if (el && !el.contains(e.target)) closeMenu(); }, true);
window.addEventListener("resize", closeMenu);
