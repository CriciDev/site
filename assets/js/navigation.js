(() => {
  const theme = document.querySelector(".themeForm");
  theme?.addEventListener("submit", () => {
    theme.elements.return_to.value = window.location.pathname + window.location.search;
  });

  for (const disclosure of document.querySelectorAll("[data-nav-disclosure]")) {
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
  }

  function filterFeedback(event, message, busy) {
    const filter = event.target.closest?.("[data-filter]");
    const status = filter?.querySelector("[data-filter-status]");
    if (!status) return;
    status.textContent = message;
    filter.querySelector("[data-filter-results]")?.setAttribute("aria-busy", String(busy));
  }

  document.addEventListener("htmx:beforeRequest", (event) => filterFeedback(event, "Atualizando resultados…", true));
  document.addEventListener("htmx:afterRequest", (event) => {
    filterFeedback(event, event.detail.successful ? "" : "Não foi possível atualizar. Tente novamente.", false);
  });

  for (const picker of document.querySelectorAll("[data-reference-picker]")) {
    const list = picker.parentElement.querySelector("textarea");
    const query = picker.querySelector("[data-reference-query]");
    const status = picker.querySelector("[data-reference-status]");
    const add = picker.querySelector("[data-reference-add]");
    picker.hidden = false;
    add.addEventListener("click", () => {
      const option = Array.from(query.list.options).find((item) => item.value === query.value);
      if (!option) {
        status.textContent = "Escolha uma sugestão da lista.";
        return;
      }
      const selected = list.value.split("\n").map((value) => value.trim()).filter(Boolean);
      if (selected.includes(option.value)) {
        status.textContent = "Este registro já está na lista.";
        return;
      }
      const updated = [...selected, option.value].join("\n");
      if (updated.length > list.maxLength) {
        status.textContent = "A lista atingiu o limite de caracteres.";
        return;
      }
      list.value = updated;
      status.textContent = "Registro adicionado.";
      query.value = "";
      query.focus();
    });
  }

  document.querySelector("body.adminShell main")?.addEventListener("submit", (event) => {
    const form = event.target;
    if (form.method !== "post") return;
    if (form.hasAttribute("data-form-pending")) {
      event.preventDefault();
      return;
    }
    const status = document.createElement("p");
    status.className = "filterStatus";
    status.setAttribute("role", "status");
    status.dataset.formStatus = "";
    status.textContent = "Enviando…";
    form.setAttribute("data-form-pending", "");
    form.append(status);
  });

  window.addEventListener("pageshow", () => {
    for (const form of document.querySelectorAll("[data-form-pending]")) {
      form.removeAttribute("data-form-pending");
      form.querySelector("[data-form-status]")?.remove();
    }
  });
})();
