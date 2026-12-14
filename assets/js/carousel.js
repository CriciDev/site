(() => {
  const carousel = document.querySelector("[data-carousel]");
  if (!carousel) return;

  const viewport = carousel.querySelector("[data-carousel-viewport]");
  const positions = [...carousel.querySelectorAll("[data-carousel-position]")];
  if (positions.length < 2) return;

  const previous = carousel.querySelector("[data-carousel-previous]");
  const next = carousel.querySelector("[data-carousel-next]");
  const status = carousel.querySelector("[data-carousel-status]");
  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
  const maxIndex = positions.length - 1;
  let current = -1;

  function readPosition() {
    const index = Math.max(0, Math.min(maxIndex, Math.round(viewport.scrollLeft / viewport.clientWidth)));
    if (index === current || Number.isNaN(index)) return;

    current = index;
    positions.forEach((link, position) => {
      if (position === index) link.setAttribute("aria-current", "true");
      else link.removeAttribute("aria-current");
    });
    previous.setAttribute("aria-disabled", String(index === 0));
    next.setAttribute("aria-disabled", String(index === maxIndex));
    status.textContent = positions[index].getAttribute("aria-label");
  }

  function goTo(position) {
    viewport.scrollTo({
      left: Math.max(0, Math.min(maxIndex, position)) * viewport.clientWidth,
      behavior: reducedMotion.matches ? "instant" : "smooth",
    });
  }

  positions.forEach((link, index) => link.addEventListener("click", (event) => {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    event.preventDefault();
    goTo(index);
  }));

  previous.addEventListener("click", () => goTo(current - 1));
  next.addEventListener("click", () => goTo(current + 1));
  viewport.addEventListener("scroll", readPosition, { passive: true });
  viewport.addEventListener("keydown", (event) => {
    if (event.target !== viewport || !["ArrowLeft", "ArrowRight"].includes(event.key)) return;
    event.preventDefault();
    goTo(current + (event.key === "ArrowRight" ? 1 : -1));
  });

  previous.hidden = false;
  next.hidden = false;
  readPosition();
})();
