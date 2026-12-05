(() => {
  const open = document.querySelector('[data-gallery-open]');
  const dialog = document.querySelector('[data-gallery-dialog]');
  const image = dialog?.querySelector('[data-gallery-image]');
  if (!open || !image || typeof dialog.showModal !== 'function') return;

  open.hidden = false;
  open.addEventListener('click', () => {
    image.src = image.dataset.galleryImage;
    dialog.showModal();
  });
  dialog.addEventListener('close', () => open.focus());
  dialog.addEventListener('keydown', (event) => {
    const direction = event.key === 'ArrowLeft' ? 'prev' : event.key === 'ArrowRight' ? 'next' : null;
    if (!direction) return;
    const link = dialog.querySelector('a[rel="' + direction + '"]');
    if (!link) return;
    event.preventDefault();
    link.click();
  });
})();
