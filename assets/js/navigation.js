(() => {
  const disclosure = document.querySelector(".navDisclosure");
  const summary = disclosure?.querySelector(".navToggle");

  if (!disclosure || !summary) return;

  const updateLabel = () => {
    summary.setAttribute(
      "aria-label",
      disclosure.open ? "Fechar navegação" : "Abrir navegação",
    );
  };

  disclosure.addEventListener("toggle", updateLabel);
  disclosure.querySelectorAll(".navMobile a").forEach((link) => {
    link.addEventListener("click", () => disclosure.removeAttribute("open"));
  });
  updateLabel();
})();
