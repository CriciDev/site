(() => {
  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
  if (reducedMotion.matches) return;

  window.requestAnimationFrame(() => {
    document.documentElement.classList.add("motionReady");
  });
})();
