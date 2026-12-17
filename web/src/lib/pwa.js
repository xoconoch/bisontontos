import { writable, get } from 'svelte/store';
import { registerVisit, getInstallSnoozedUntil, snoozeInstall } from './prefs.js';
import { toast, dismissToast } from './ui.svelte.js';

export const isOnline = writable(typeof navigator === 'undefined' ? true : navigator.onLine);
export const isStandalone = writable(false);
export const installBannerVisible = writable(false);
export const installHelpOpen = writable(false);
export const updateAvailable = writable(false);

let deferredInstallPrompt = null;
let updateToastId = null;
let reloadingForUpdate = false;

function isIosDevice() {
  if (typeof navigator === 'undefined') return false;
  const ua = navigator.userAgent || '';
  const ios = /iPad|iPhone|iPod/.test(ua) || (ua.includes('Macintosh') && navigator.maxTouchPoints > 1);
  return ios;
}

function isMobileViewport() {
  return typeof window !== 'undefined' && window.matchMedia('(max-width: 860px)').matches;
}

function detectStandalone() {
  if (typeof window === 'undefined') return false;
  return window.matchMedia('(display-mode: standalone)').matches || window.navigator.standalone === true;
}

export function refreshInstallBanner() {
  const standalone = get(isStandalone);
  const ios = isIosDevice();
  const visits = registerVisit();
  const snoozed = Date.now() < getInstallSnoozedUntil();
  const canPrompt = Boolean(deferredInstallPrompt);
  const eligible = !standalone && isMobileViewport() && visits >= 2 && !snoozed && (canPrompt || ios);
  installBannerVisible.set(eligible);
}

export async function promptInstall() {
  if (get(isStandalone)) return 'installed';
  if (isIosDevice()) {
    installHelpOpen.set(true);
    return 'instructions';
  }
  if (deferredInstallPrompt) {
    const event = deferredInstallPrompt;
    deferredInstallPrompt = null;
    try {
      event.prompt();
      const choice = await event.userChoice;
      installBannerVisible.set(false);
      if (choice && choice.outcome === 'accepted') toast('Bisontontos se está instalando', { type: 'success' });
      return choice ? choice.outcome : 'dismissed';
    } catch {
      installHelpOpen.set(true);
      return 'instructions';
    }
  }
  installHelpOpen.set(true);
  return 'instructions';
}

export function dismissInstallBanner() {
  snoozeInstall(14);
  installBannerVisible.set(false);
}

export function openInstallHelp() {
  installHelpOpen.set(true);
}

export function closeInstallHelp() {
  installHelpOpen.set(false);
}

function showUpdateToast() {
  updateAvailable.set(true);
  if (updateToastId) dismissToast(updateToastId);
  updateToastId = toast('Nueva versión disponible', {
    type: 'update',
    duration: 0,
    action: {
      label: 'Actualizar',
      onClick: applyUpdate
    }
  });
}

export async function applyUpdate() {
  if (!('serviceWorker' in navigator)) return;
  const reg = await navigator.serviceWorker.getRegistration();
  if (reg && reg.waiting) {
    reloadingForUpdate = true;
    reg.waiting.postMessage({ type: 'SKIP_WAITING' });
  } else {
    window.location.reload();
  }
}

export function initPwa() {
  if (typeof window === 'undefined') return;

  isStandalone.set(detectStandalone());
  isOnline.set(navigator.onLine);

  window.addEventListener('online', () => {
    isOnline.set(true);
    toast('De nuevo en línea', { type: 'success', duration: 2600 });
  });
  window.addEventListener('offline', () => {
    isOnline.set(false);
  });

  window.addEventListener('beforeinstallprompt', (event) => {
    event.preventDefault();
    deferredInstallPrompt = event;
    refreshInstallBanner();
  });

  window.addEventListener('appinstalled', () => {
    deferredInstallPrompt = null;
    isStandalone.set(true);
    installBannerVisible.set(false);
    toast('Bisontontos se instaló correctamente', { type: 'success' });
  });

  if (isMobileViewport()) {
    refreshInstallBanner();
  }

  if (!('serviceWorker' in navigator) || !import.meta.env.PROD) return;

  let refreshing = false;
  navigator.serviceWorker.addEventListener('controllerchange', () => {
    if (!reloadingForUpdate || refreshing) return;
    refreshing = true;
    window.location.reload();
  });

  navigator.serviceWorker.register('/sw.js').then((reg) => {
    const trackWorker = (worker) => {
      if (!worker) return;
      const onState = () => {
        if (worker.state === 'installed' && navigator.serviceWorker.controller) {
          showUpdateToast();
        }
      };
      worker.addEventListener('statechange', onState);
      onState();
    };

    if (reg.waiting && navigator.serviceWorker.controller) showUpdateToast();
    if (reg.installing) trackWorker(reg.installing);
    reg.addEventListener('updatefound', () => trackWorker(reg.installing));

    const checkForUpdate = () => {
      if (document.visibilityState === 'visible') reg.update().catch(() => {});
    };
    document.addEventListener('visibilitychange', checkForUpdate);
    window.setInterval(checkForUpdate, 30 * 60 * 1000);
  }).catch(() => {
    // El service worker es una mejora progresiva.
  });
}
