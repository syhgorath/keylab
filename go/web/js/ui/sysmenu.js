/* KeyLab — üst çubuktaki "Kilitle ve çık" menüsü (#sys-btn → #sys-menu): kasayı kilitle, ekranı gizle, kısayollar, çıkış.
   Öğelerin işi kendi modüllerindedir (vault.js, privacy.js, shortcuts.js, quit.js); burası yalnız açar, kapatır ve klavyeyle gezdirir. */
import { $, $$ } from "../lib/util.js";

export function initSysMenu() {
  const btn = $("#sys-btn"), menu = $("#sys-menu");
  const isOpen = () => menu.classList.contains("open");
  const items = () => $$("button", menu).filter(b => !b.hidden);
  function close(focus) {
    if (!isOpen()) return;
    menu.classList.remove("open"); btn.setAttribute("aria-expanded", "false");
    if (focus) btn.focus();
  }
  function open() {
    menu.classList.add("open"); btn.setAttribute("aria-expanded", "true");
    const b = btn.getBoundingClientRect(), r = menu.getBoundingClientRect();
    menu.style.left = Math.max(8, Math.min(b.right - r.width, innerWidth - r.width - 8)) + "px";
    menu.style.top = b.bottom + 6 + "px";
    items()[0].focus();
  }
  btn.addEventListener("click", () => (isOpen() ? close(true) : open()));
  // yakalama aşaması: önce menü kapanır ve odak düğmeye döner, sonra öğenin kendi işi koşar (açılan pencere kapanınca odak düğmeye gelir)
  menu.addEventListener("click", e => { if (e.target.closest("button")) close(true); }, true);
  document.addEventListener("click", e => { if (!menu.contains(e.target) && !btn.contains(e.target)) close(false); });
  menu.addEventListener("focusout", e => { if (e.relatedTarget && !menu.contains(e.relatedTarget) && e.relatedTarget !== btn) close(false); });
  menu.addEventListener("keydown", e => {
    const l = items(), i = l.indexOf(document.activeElement);
    const to = { ArrowDown: (i + 1) % l.length, ArrowUp: (i - 1 + l.length) % l.length, Home: 0, End: l.length - 1 }[e.key];
    if (to !== undefined) { e.preventDefault(); l[to].focus(); }
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(true); }
  });
}
