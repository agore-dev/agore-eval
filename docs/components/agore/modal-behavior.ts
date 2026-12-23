export const FOCUSABLE_SELECTOR = [
  'a[href]',
  'area[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  'iframe',
  'object',
  'embed',
  '[contenteditable]:not([contenteditable="false"])',
  '[tabindex]:not([tabindex="-1"])',
].join(',');

export function getFocusableElements(container: HTMLElement): HTMLElement[] {
  return Array.from(container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter((element) => {
    if (element.hasAttribute('disabled') || element.getAttribute('aria-hidden') === 'true') return false;
    if (element.closest('[inert]')) return false;
    if (element.tabIndex < 0) return false;
    const style = window.getComputedStyle(element);
    if (style.display === 'none' || style.visibility === 'hidden') return false;
    return element.getClientRects().length > 0;
  });
}

function shouldSkipInert(element: Element): boolean {
  if (!(element instanceof HTMLElement)) return true;
  if (['SCRIPT', 'STYLE', 'LINK', 'NOSCRIPT', 'TEMPLATE'].includes(element.tagName)) return true;
  if (element.getAttribute('role') === 'presentation') return true;
  if (element.classList.contains('backdrop-blur-xs')) return true;
  if (element.hasAttribute('data-base-ui-focus-guard')) return true;
  return false;
}

/**
 * Marks every sibling subtree outside the modal's ancestor chain as inert.
 * Works for both portaled dialogs and drawers rendered inside the app root.
 */
export function inertBackgroundExcept(container: HTMLElement): () => void {
  const saved = new Map<HTMLElement, boolean>();
  let node: Element | null = container;

  while (node && node !== document.body) {
    const parent: HTMLElement | null = node.parentElement;
    if (!parent) break;
    const siblings = Array.from(parent.children);
    for (const sibling of siblings) {
      if (sibling === node || shouldSkipInert(sibling)) continue;
      const element = sibling as HTMLElement;
      saved.set(element, element.inert);
      element.inert = true;
    }
    node = parent;
  }

  return () => {
    for (const [element, wasInert] of saved) element.inert = wasInert;
  };
}

export interface ModalDialogOptions {
  container: HTMLElement;
  onClose: () => void;
  initialFocus?: HTMLElement | null;
  returnFocus?: HTMLElement | null;
  /** Accessible name applied when the modal container does not already have one. */
  ariaLabel?: string;
}

/**
 * Activates modal semantics, scroll lock, background inertness, focus
 * containment, Escape handling, and focus restoration for an open dialog.
 */
export function activateModalDialog({
  container,
  onClose,
  initialFocus,
  returnFocus,
  ariaLabel,
}: ModalDialogOptions): () => void {
  const previousActive = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const restoreTarget = returnFocus ?? previousActive;
  const previousOverflow = document.body.style.overflow;
  const hadTabIndex = container.hasAttribute('tabindex');

  if (!container.hasAttribute('role')) container.setAttribute('role', 'dialog');
  container.setAttribute('aria-modal', 'true');
  if (ariaLabel && !container.getAttribute('aria-label') && !container.getAttribute('aria-labelledby')) {
    container.setAttribute('aria-label', ariaLabel);
  }
  if (!hadTabIndex) container.setAttribute('tabindex', '-1');

  document.body.style.overflow = 'hidden';
  const restoreInert = inertBackgroundExcept(container);

  const focusInitial = () => {
    const target = initialFocus ?? getFocusableElements(container)[0] ?? container;
    if (target && container.contains(target) && document.activeElement !== target) {
      target.focus({ preventScroll: true });
    } else if (target === container) {
      container.focus({ preventScroll: true });
    }
  };

  const raf = requestAnimationFrame(focusInitial);

  const onKeyDown = (event: KeyboardEvent) => {
    // Let a nested layer (e.g. a language/page-actions popover opened from
    // inside a drawer) handle its own Tab and Escape keys first.
    const activeLayer = document.activeElement instanceof HTMLElement
      ? document.activeElement.closest<HTMLElement>('[role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"]')
      : null;
    if (activeLayer && activeLayer !== container) return;

    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      onClose();
      return;
    }
    if (event.key !== 'Tab') return;

    const focusable = getFocusableElements(container);
    if (focusable.length === 0) {
      event.preventDefault();
      event.stopPropagation();
      container.focus({ preventScroll: true });
      return;
    }

    const active = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const currentIndex = active ? focusable.indexOf(active) : -1;
    event.preventDefault();
    event.stopPropagation();

    if (currentIndex === -1) {
      (event.shiftKey ? focusable[focusable.length - 1] : focusable[0]).focus();
      return;
    }

    const nextIndex = event.shiftKey
      ? (currentIndex - 1 + focusable.length) % focusable.length
      : (currentIndex + 1) % focusable.length;
    focusable[nextIndex].focus();
  };

  document.addEventListener('keydown', onKeyDown, true);

  return () => {
    cancelAnimationFrame(raf);
    document.removeEventListener('keydown', onKeyDown, true);
    restoreInert();
    document.body.style.overflow = previousOverflow;
    if (!hadTabIndex) container.removeAttribute('tabindex');

    const active = document.activeElement;
    const focusIsInsideOrLost = !active || active === document.body || container.contains(active);
    if (focusIsInsideOrLost && restoreTarget?.isConnected) {
      restoreTarget.focus({ preventScroll: true });
    }
  };
}
