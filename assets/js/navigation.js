(() => {
  const theme = document.querySelector(".themeForm");
  theme?.addEventListener("submit", () => {
    theme.elements.return_to.value = window.location.pathname + window.location.search;
  });

  const disclosure = document.querySelector(".navDisclosure");
  if (!disclosure) return;

  disclosure.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || !disclosure.open) return;
    event.preventDefault();
    disclosure.open = false;
    disclosure.querySelector("summary").focus();
  });

  function closeOutside(event) {
    if (disclosure.open && !disclosure.contains(event.target)) disclosure.open = false;
  }

  document.addEventListener("focusin", closeOutside);
  document.addEventListener("pointerdown", closeOutside);
})();
