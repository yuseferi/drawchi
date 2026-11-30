import { useLayoutEffect } from 'react';

type Entry = { dialog: HTMLElement; previous: HTMLElement | null };
const stack: Entry[] = [];
const focusables = (dialog: HTMLElement) => Array.from(dialog.querySelectorAll<HTMLElement>('button:not(:disabled),a[href],input:not(:disabled),select:not(:disabled),textarea:not(:disabled),[tabindex]:not([tabindex="-1"])')).filter(el => el.getClientRects().length > 0 && !el.closest('[inert]'));
function focusTop() {
  const dialog = stack.at(-1)?.dialog;
  if (dialog && !dialog.contains(document.activeElement)) (focusables(dialog)[0] || dialog).focus();
}
function update() {
  const shell = document.querySelector('.app-shell');
  for (const element of [shell?.querySelector<HTMLElement>(':scope > .sidebar-layer'), shell?.querySelector<HTMLElement>(':scope > .workspace')]) if (element) element.inert = stack.length > 0;
  stack.forEach((entry, index) => {
    const container = entry.dialog.parentElement;
    if (container) { container.inert = index !== stack.length - 1; container.style.zIndex = String(100 + index); }
  });
  focusTop();
}
function key(event: KeyboardEvent) {
  if (event.key !== 'Tab') return;
  const dialog = stack.at(-1)?.dialog;
  if (!dialog) return;
  const items = focusables(dialog);
  if (!items.length) { event.preventDefault(); dialog.focus(); return; }
  const index = items.indexOf(document.activeElement as HTMLElement);
  if (event.shiftKey && index <= 0) { event.preventDefault(); items[items.length - 1].focus(); }
  else if (!event.shiftKey && (index < 0 || index === items.length - 1)) { event.preventDefault(); items[0].focus(); }
}
function checkFocus(event: FocusEvent) { if (stack.length && !stack.at(-1)!.dialog.contains(event.target as Node)) focusTop(); }
// If the focused control is disabled or re-rendered away, the browser moves focus to <body>
// without a focusin event. Put it back in the top dialog.
function lostFocus(event: FocusEvent) {
  if (!stack.length || event.relatedTarget) return;
  setTimeout(() => { if (stack.length && (document.activeElement === document.body || !document.activeElement)) focusTop(); }, 0);
}

// The last element focused outside any open dialog: the dialog's opener. Needed because a
// dialog usually moves focus into itself (autoFocus) before the observer below notices it.
let lastOutside: HTMLElement | null = null;
// Only drawvault's own dialogs. Excalidraw renders popovers (colour pickers, menus) with
// role="dialog" aria-modal="true" inside the canvas; treating those as modals made the whole
// workspace inert and blocked drawing.
const APP_DIALOGS = '[role="dialog"][aria-modal="true"]:not(.excalidraw [role="dialog"])';
function trackFocus(event: FocusEvent) {
  const target = event.target as HTMLElement | null;
  if (target && target !== document.body && !target.closest(APP_DIALOGS)) lastOutside = target;
}
function open(dialog: HTMLElement) {
  if (stack.some(entry => entry.dialog === dialog)) return;
  const active = document.activeElement as HTMLElement | null;
  const previous = active && active !== document.body && !dialog.contains(active) ? active : stack.at(-1)?.dialog.contains(lastOutside) ? lastOutside : stack.length ? null : lastOutside;
  const entry = { dialog, previous: previous ?? (stack.at(-1)?.dialog.contains(active) ? active : null) };
  if (!stack.length) { document.addEventListener('keydown', key, true); document.addEventListener('focusin', checkFocus, true); document.addEventListener('focusout', lostFocus, true); }
  stack.push(entry); update();
}
function close(entry: Entry) {
  const index = stack.indexOf(entry);
  if (index < 0) return;
  const wasTop = index === stack.length - 1;
  stack.splice(index, 1);
  const container = entry.dialog.parentElement;
  if (container) { container.inert = false; container.style.removeProperty('z-index'); }
  if (!stack.length) { document.removeEventListener('keydown', key, true); document.removeEventListener('focusin', checkFocus, true); document.removeEventListener('focusout', lostFocus, true); }
  update();
  if (wasTop && entry.previous?.isConnected && (!stack.length || stack.at(-1)!.dialog.contains(entry.previous))) entry.previous.focus();
}

/**
 * Traps keyboard focus in whichever modal dialog ([role=dialog][aria-modal=true]) was opened
 * last, makes everything behind it inert, and restores focus to the element that opened it
 * when it closes. Dialogs are tracked in the order they appear in the DOM over time (a stack),
 * so a confirmation opened over History, or the palette over a drawer, gets focus correctly.
 * Mount once at the app root; no per-dialog wiring needed.
 */
export function useModalDialogs() {
  useLayoutEffect(() => {
    document.addEventListener('focusin', trackFocus, true);
    const sync = () => {
      for (const entry of [...stack]) if (!entry.dialog.isConnected) close(entry);
      document.querySelectorAll<HTMLElement>(APP_DIALOGS).forEach(open);
    };
    sync();
    const observer = new MutationObserver(sync);
    observer.observe(document.body, { childList: true, subtree: true });
    return () => { observer.disconnect(); document.removeEventListener('focusin', trackFocus, true); for (const entry of [...stack]) close(entry); };
  }, []);
}
