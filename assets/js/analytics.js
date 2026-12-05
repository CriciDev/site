(() => {
  const trackingDisabled = navigator.globalPrivacyControl === true ||
    [navigator.doNotTrack, window.doNotTrack].some((value) => value === "1" || value === "yes");
  if (trackingDisabled || !window.crypto) return;

  const pathname = window.location.pathname.replace(/\/+$/, "") || "/";
  const pages = ["/", "/eventos", "/galeria", "/projetos", "/vagas", "/sobre", "/apoie", "/contato",
    "/conduta", "/privacidade", "/ecossistema", "/conhecimento", "/colaboradores"];
  if (["/eventos/sugerir", "/eventos/palestrar", "/projetos/sugerir"].includes(pathname)) return;
  const routePatterns = [
    [/^\/eventos\/[a-z0-9]+(?:-[a-z0-9]+)*$/, "/eventos/:evento"],
    [/^\/galeria\/midia\/[a-z0-9]+(?:-[a-z0-9]+)*$/, "/galeria/midia/:registro"],
    [/^\/projetos\/[a-z0-9]+(?:-[a-z0-9]+)*$/, "/projetos/:projeto"],
    [/^\/retrospectiva\/\d{4}$/, "/retrospectiva/:ano"],
  ];
  const page = pages.includes(pathname) ? pathname : routePatterns.find(([pattern]) => pattern.test(pathname))?.[1];
  if (!page) return;

  const stateKey = "cricidev.analytics.v2";
  const timeout = 30 * 60 * 1000;
  const maxDuration = 24 * 60 * 60 * 1000;
  let state;
  let activeSince = null;
  let viewed = false;

  function readSession() {
    try {
      const saved = JSON.parse(sessionStorage.getItem(stateKey));
      if (saved && typeof saved.id === "string" && Number.isInteger(saved.sequence) &&
          Number.isFinite(saved.lastSeen) && Number.isFinite(saved.duration)) return saved;
    } catch (_) {}
    return state;
  }

  function randomID() {
    return crypto.randomUUID?.() ?? Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
      byte.toString(16).padStart(2, "0")).join("");
  }

  async function deliver(payload) {
    const options = {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
      keepalive: true,
      credentials: "omit",
      referrerPolicy: "no-referrer",
    };
    for (let attempt = 0; attempt < 2; attempt++) {
      try {
        const response = await fetch("/api/events", options);
        if (response.ok || response.status < 500) return;
      } catch (_) {}
    }
  }

  function foregroundDuration(at) {
    const elapsed = activeSince === null ? 0 : Math.max(0, at - activeSince);
    return Math.min(maxDuration, state.duration + elapsed);
  }

  function record(type, target) {
    state.lastSeen = Date.now();
    state.sequence += 1;
    try { sessionStorage.setItem(stateKey, JSON.stringify(state)); } catch (_) {}
    deliver({
      id: randomID(),
      type,
      session_id: state.id,
      path: page,
      duration_ms: foregroundDuration(state.lastSeen),
      sequence: state.sequence,
      target,
    });
  }

  function open() {
    if (activeSince !== null || document.visibilityState === "hidden") return;
    state = readSession();
    const time = Date.now();
    const elapsed = state && time - state.lastSeen;
    const newSession = !state || elapsed < 0 || elapsed >= timeout;
    if (newSession) {
      state = { id: randomID(), sequence: 0, lastSeen: time, duration: 0 };
      viewed = false;
    }
    activeSince = time;
    record(newSession ? "session_start" : "heartbeat");
    if (!viewed) {
      viewed = true;
      record("pageview");
    }
  }

  function close() {
    if (activeSince === null) return;
    state.duration = foregroundDuration(Date.now());
    activeSince = null;
    record("session_end");
  }

  function trackClick(event) {
    if (activeSince === null || (event.type === "auxclick" && event.button !== 1)) return;
    const link = event.target.closest?.("a[href]");
    if (!link) return;
    const action = link.getAttribute("data-track") || "";
    if (action === "whatsapp" || action.startsWith("cta_join_") || link.hostname === "chat.whatsapp.com") {
      record("click", "whatsapp");
    } else if (link.hostname === "github.com") {
      record("click", "github");
    } else if (action === "registration") {
      record("click", "registration");
    }
  }

  document.addEventListener("click", trackClick, true);
  document.addEventListener("auxclick", trackClick, true);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") close();
    else open();
  });
  window.addEventListener("pagehide", () => {
    close();
    viewed = false;
  });
  window.addEventListener("pageshow", (event) => { if (event.persisted) open(); });
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", open, { once: true });
  else open();
})();
