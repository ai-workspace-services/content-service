(() => {
  const index = document.querySelector("[data-blog-template]");
  const select = index?.querySelector("[data-blog-layout-select]");
  const content = index?.querySelector("[data-blog-layout-content]");
  if (!select || !content) return;

  const storageKey = "xworktech-blog-layout";
  const variants = new Map(
    Array.from(index.querySelectorAll("template[data-blog-layout-option]"), (template) => [
      template.dataset.blogLayoutOption,
      template.content,
    ]),
  );
  const original = document.createDocumentFragment();
  for (const child of content.childNodes) original.append(child.cloneNode(true));
  variants.set(index.dataset.blogTemplate, original);

  function applyLayout(name) {
    if (!variants.has(name) || name === index.dataset.blogTemplate) return;
    const variant = variants.get(name);
    content.replaceChildren(variant.cloneNode(true));
    index.classList.replace(`xworktech-blog-index--${index.dataset.blogTemplate}`, `xworktech-blog-index--${name}`);
    index.dataset.blogTemplate = name;
    select.value = name;
  }

  try {
    applyLayout(localStorage.getItem(storageKey));
  } catch {
    // Browser storage can be disabled. The selector still works for this page.
  }
  select.closest("label").hidden = false;
  select.addEventListener("change", () => {
    applyLayout(select.value);
    try {
      localStorage.setItem(storageKey, select.value);
    } catch {
      // Keep the selected layout in this document.
    }
  });
})();
