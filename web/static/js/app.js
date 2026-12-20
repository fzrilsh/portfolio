(() => {
  'use strict';

  // 1. Mobile Navigation Drawer (<dialog>)
  const drawer = document.getElementById('mobile-drawer');
  const openDrawerBtn = document.getElementById('mobile-menu-open');
  const closeDrawerBtn = document.getElementById('mobile-menu-close');

  if (drawer && openDrawerBtn && typeof drawer.showModal === 'function') {
    const syncExpanded = (open) => {
      openDrawerBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
    };

    openDrawerBtn.addEventListener('click', () => {
      drawer.showModal();
      syncExpanded(true);
    });

    if (closeDrawerBtn) {
      closeDrawerBtn.addEventListener('click', () => drawer.close());
    }

    drawer.addEventListener('close', () => syncExpanded(false));

    // Light dismiss on backdrop click
    drawer.addEventListener('click', (e) => {
      const rect = drawer.getBoundingClientRect();
      if (
        e.clientX < rect.left ||
        e.clientX > rect.right ||
        e.clientY < rect.top ||
        e.clientY > rect.bottom
      ) {
        drawer.close();
      }
    });

    drawer.querySelectorAll('a[href]').forEach((link) => {
      link.addEventListener('click', () => drawer.close());
    });
  }

  // 2. Hero Network Background Canvas (pause on hidden, off-screen, or reduced motion)
  const canvas = document.getElementById('network-bg');
  if (canvas && canvas.getContext) {
    const prefersReducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
    if (!prefersReducedMotion.matches) {
      const ctx = canvas.getContext('2d');
      let width = 0;
      let height = 0;
      let nodes = [];
      let rafId = null;
      let isVisible = true;
      const maxDistance = 140;
      const speed = 0.25;

      const initCanvas = () => {
        const rect = canvas.parentElement ? canvas.parentElement.getBoundingClientRect() : null;
        width = canvas.width = rect ? Math.max(300, Math.floor(rect.width)) : window.innerWidth;
        height = canvas.height = rect ? Math.max(300, Math.floor(rect.height)) : window.innerHeight;
        const count = width < 768 ? 22 : 44;
        nodes = [];
        for (let i = 0; i < count; i++) {
          nodes.push({
            x: Math.random() * width,
            y: Math.random() * height,
            vx: (Math.random() - 0.5) * speed,
            vy: (Math.random() - 0.5) * speed,
          });
        }
      };

      const step = () => {
        if (!isVisible || document.hidden || prefersReducedMotion.matches) {
          rafId = null;
          return;
        }
        ctx.clearRect(0, 0, width, height);
        for (let i = 0; i < nodes.length; i++) {
          const n = nodes[i];
          n.x += n.vx;
          n.y += n.vy;
          if (n.x < 0 || n.x > width) n.vx *= -1;
          if (n.y < 0 || n.y > height) n.vy *= -1;

          ctx.beginPath();
          ctx.arc(n.x, n.y, 1.75, 0, Math.PI * 2);
          ctx.fillStyle = 'rgba(0, 212, 255, 0.45)';
          ctx.fill();

          for (let j = i + 1; j < nodes.length; j++) {
            const m = nodes[j];
            const dx = m.x - n.x;
            const dy = m.y - n.y;
            const dist = Math.hypot(dx, dy);
            if (dist < maxDistance) {
              ctx.beginPath();
              ctx.moveTo(n.x, n.y);
              ctx.lineTo(m.x, m.y);
              ctx.strokeStyle = `rgba(0, 212, 255, ${(1 - dist / maxDistance) * 0.35})`;
              ctx.lineWidth = 0.6;
              ctx.stroke();
            }
          }
        }
        rafId = requestAnimationFrame(step);
      };

      const startLoop = () => {
        if (!rafId && isVisible && !document.hidden && !prefersReducedMotion.matches) {
          rafId = requestAnimationFrame(step);
        }
      };

      const stopLoop = () => {
        if (rafId) {
          cancelAnimationFrame(rafId);
          rafId = null;
        }
      };

      initCanvas();
      startLoop();

      let resizeTimer;
      window.addEventListener('resize', () => {
        clearTimeout(resizeTimer);
        resizeTimer = setTimeout(initCanvas, 150);
      });

      document.addEventListener('visibilitychange', () => {
        if (document.hidden) stopLoop();
        else startLoop();
      });

      if ('IntersectionObserver' in window) {
        const observer = new IntersectionObserver((entries) => {
          isVisible = entries[0]?.isIntersecting ?? true;
          if (isVisible) startLoop();
          else stopLoop();
        });
        observer.observe(canvas);
      }

      prefersReducedMotion.addEventListener('change', (e) => {
        if (e.matches) {
          stopLoop();
          ctx.clearRect(0, 0, width, height);
        } else {
          startLoop();
        }
      });
    }
  }

  // 3. Admin Delete Confirmation Dialog
  const deleteDialog = document.getElementById('delete-confirm-dialog');
  const deleteForm = document.getElementById('delete-confirm-form');
  const deleteTitleEl = document.getElementById('delete-confirm-target');
  const deleteCancelBtn = document.getElementById('delete-confirm-cancel');

  if (deleteDialog && deleteForm && typeof deleteDialog.showModal === 'function') {
    document.querySelectorAll('[data-delete-action]').forEach((btn) => {
      btn.addEventListener('click', () => {
        deleteForm.setAttribute('action', btn.getAttribute('data-delete-action') || '');
        if (deleteTitleEl) {
          deleteTitleEl.textContent = btn.getAttribute('data-delete-title') || 'this item';
        }
        deleteDialog.showModal();
      });
    });

    if (deleteCancelBtn) {
      deleteCancelBtn.addEventListener('click', () => deleteDialog.close());
    }
  }

  // 4. Auto-slug helper (shared by Post and Project admin forms)
  const titleInput = document.querySelector('[data-slug-source]');
  const slugInput = document.querySelector('[data-slug-target]');
  if (titleInput && slugInput) {
    let slugEditedManually = slugInput.value.trim().length > 0;
    slugInput.addEventListener('input', () => {
      slugEditedManually = slugInput.value.trim().length > 0;
    });
    titleInput.addEventListener('input', () => {
      if (slugEditedManually) return;
      slugInput.value = titleInput.value
        .toLowerCase()
        .trim()
        .replace(/[^a-z0-9\s-]/g, '')
        .replace(/[\s_-]+/g, '-')
        .replace(/^-+|-+$/g, '');
    });
  }

  // 5. Excerpt SEO character counter (120-160 recommended)
  const excerptInput = document.getElementById('excerpt');
  const excerptCounter = document.getElementById('excerpt-counter');
  if (excerptInput && excerptCounter) {
    const updateCounter = () => {
      const len = excerptInput.value.trim().length;
      let status = 'Target: 120 to 160 chars';
      if (len >= 120 && len <= 160) status = 'Optimal SEO length';
      else if (len > 160) status = 'Over 160 chars (may truncate)';
      excerptCounter.textContent = `${len} / 160 chars (${status})`;
    };
    updateCounter();
    excerptInput.addEventListener('input', updateCounter);
  }

  // 6. Admin Image Upload helper (cover/project image + markdown editor drop/insert)
  const csrfInput = document.querySelector('input[name="csrf_token"]');
  const getCSRFToken = () =>
    (csrfInput && csrfInput.value) ||
    document.querySelector('meta[name="csrf-token"]')?.getAttribute('content') ||
    '';

  const uploadImage = async (file) => {
    const formData = new FormData();
    formData.append('image', file);
    const csrf = getCSRFToken();
    if (csrf) formData.append('csrf_token', csrf);

    const res = await fetch('/admin/upload', {
      method: 'POST',
      headers: csrf ? { 'X-CSRF-Token': csrf } : {},
      body: formData,
    });
    if (!res.ok) {
      const text = await res.text();
      throw new Error(text || `Upload failed (${res.status})`);
    }
    const data = await res.json();
    if (!data.url) throw new Error('Server did not return an image URL');
    return data.url;
  };

  // Single image input field upload button (cover_image / image_url)
  document.querySelectorAll('[data-image-upload-for]').forEach((fileInput) => {
    const targetId = fileInput.getAttribute('data-image-upload-for');
    const urlField = targetId ? document.getElementById(targetId) : null;
    const statusEl = document.getElementById(`${targetId}-status`);
    const previewImg = document.getElementById(`${targetId}-preview`);

    fileInput.addEventListener('change', async () => {
      const file = fileInput.files && fileInput.files[0];
      if (!file || !urlField) return;
      if (statusEl) statusEl.textContent = 'Uploading image...';
      try {
        const url = await uploadImage(file);
        urlField.value = url;
        if (previewImg) {
          previewImg.src = url;
          previewImg.classList.remove('hidden');
        }
        if (statusEl) statusEl.textContent = `Uploaded: ${url}`;
      } catch (err) {
        if (statusEl) statusEl.textContent = `Error: ${err.message}`;
      } finally {
        fileInput.value = '';
      }
    });
  });

  // 7. Markdown Editor Toolbar, Image Insertion & Live Preview
  const mdTextarea = document.getElementById('content_md');
  const editorStatus = document.getElementById('editor-upload-status');
  const insertAtCursor = (before, after = '', placeholder = '') => {
    if (!mdTextarea) return;
    const start = mdTextarea.selectionStart;
    const end = mdTextarea.selectionEnd;
    const selected = mdTextarea.value.slice(start, end) || placeholder;
    const replacement = `${before}${selected}${after}`;
    mdTextarea.setRangeText(replacement, start, end, 'select');
    mdTextarea.focus();
    const cursorPos = start + before.length + selected.length;
    if (!mdTextarea.value.slice(start, end)) {
      mdTextarea.setSelectionRange(start + before.length, cursorPos);
    }
  };

  if (mdTextarea) {
    document.querySelectorAll('[data-md-action]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const action = btn.getAttribute('data-md-action');
        if (action === 'h2') insertAtCursor('\n## ', '\n', 'Heading');
        else if (action === 'h3') insertAtCursor('\n### ', '\n', 'Subheading');
        else if (action === 'bold') insertAtCursor('**', '**', 'bold text');
        else if (action === 'italic') insertAtCursor('*', '*', 'italic text');
        else if (action === 'code') insertAtCursor('\n```go\n', '\n```\n', '// code');
        else if (action === 'link') insertAtCursor('[', '](https://)', 'link text');
      });
    });

    const mdFilePicker = document.getElementById('md-image-picker');
    const handleMarkdownImageFile = async (file) => {
      if (!file || !file.type.startsWith('image/')) return;
      if (editorStatus) editorStatus.textContent = `Uploading ${file.name}...`;
      try {
        const url = await uploadImage(file);
        const alt = file.name.replace(/\.[^.]+$/, '').replace(/[-_]+/g, ' ');
        insertAtCursor(`\n![${alt}](${url})\n`);
        if (editorStatus) editorStatus.textContent = `Inserted ${url}`;
      } catch (err) {
        if (editorStatus) editorStatus.textContent = `Error: ${err.message}`;
      }
    };

    if (mdFilePicker) {
      mdFilePicker.addEventListener('change', () => {
        const file = mdFilePicker.files && mdFilePicker.files[0];
        if (file) handleMarkdownImageFile(file);
        mdFilePicker.value = '';
      });
    }

    mdTextarea.addEventListener('dragover', (e) => {
      e.preventDefault();
      mdTextarea.classList.add('border-accent');
    });
    mdTextarea.addEventListener('dragleave', () => {
      mdTextarea.classList.remove('border-accent');
    });
    mdTextarea.addEventListener('drop', (e) => {
      e.preventDefault();
      mdTextarea.classList.remove('border-accent');
      const file = e.dataTransfer?.files?.[0];
      if (file) handleMarkdownImageFile(file);
    });

    // Live Preview tabs & Split toggle
    const tabWrite = document.getElementById('tab-write');
    const tabPreview = document.getElementById('tab-preview');
    const writePane = document.getElementById('editor-write-pane');
    const previewPane = document.getElementById('editor-preview-pane');
    const previewOutput = document.getElementById('editor-preview-output');

    const loadPreview = async () => {
      if (!previewOutput) return;
      previewOutput.innerHTML = '<p class="text-subtle">Rendering markdown preview...</p>';
      try {
        const body = new URLSearchParams();
        body.set('content_md', mdTextarea.value);
        const csrf = getCSRFToken();
        if (csrf) body.set('csrf_token', csrf);

        const headers = { 'Content-Type': 'application/x-www-form-urlencoded' };
        if (csrf) headers['X-CSRF-Token'] = csrf;

        const res = await fetch('/admin/preview', {
          method: 'POST',
          headers,
          body: body.toString(),
        });
        if (!res.ok) throw new Error(`Preview failed (${res.status})`);
        const html = await res.text();
        previewOutput.innerHTML = html || '<p class="text-subtle">Nothing to preview yet.</p>';
      } catch (err) {
        previewOutput.innerHTML = `<p class="text-danger">Error: ${err.message}</p>`;
      }
    };

    if (tabWrite && tabPreview && writePane && previewPane) {
      tabWrite.addEventListener('click', () => {
        tabWrite.setAttribute('aria-pressed', 'true');
        tabPreview.setAttribute('aria-pressed', 'false');
        writePane.classList.remove('hidden');
        previewPane.classList.add('hidden');
      });

      tabPreview.addEventListener('click', () => {
        tabWrite.setAttribute('aria-pressed', 'false');
        tabPreview.setAttribute('aria-pressed', 'true');
        writePane.classList.add('hidden');
        previewPane.classList.remove('hidden');
        loadPreview();
      });
    }
  }

  // 8. Admin Repeatable Form Blocks & Checkbox Sync
  document.addEventListener('change', (e) => {
    const cb = e.target.closest('[data-sync-checkbox]');
    if (!cb) return;
    const h = cb.parentElement?.querySelector('[data-sync-hidden]');
    if (h) h.value = cb.checked ? '1' : '0';
  });
  document.addEventListener('click', (e) => {
    const add = e.target.closest('[data-repeater-add]');
    if (add) {
      const k = add.getAttribute('data-repeater-add');
      const box = document.querySelector(`[data-repeater="${k}"]`);
      const list = box?.querySelector(`[data-repeater-list="${k}"]`);
      const tpl = box?.querySelector(`template[data-repeater-template="${k}"]`);
      if (list && tpl) {
        list.appendChild(tpl.content.cloneNode(true));
        list.lastElementChild?.querySelector('input:not([type="hidden"]),textarea')?.focus();
      }
      return;
    }
    e.target.closest('[data-repeater-remove]')?.closest('[data-repeater-item]')?.remove();
  });

  // 9. Settings: Test Gemini Connection
  const testGeminiBtn = document.getElementById('test-gemini-btn');
  const testGeminiStatus = document.getElementById('test-gemini-status');
  if (testGeminiBtn && testGeminiStatus) {
    testGeminiBtn.addEventListener('click', async () => {
      testGeminiBtn.disabled = true;
      testGeminiStatus.textContent = 'Testing connection...';
      testGeminiStatus.className = 'hint';
      try {
        const res = await fetch(testGeminiBtn.getAttribute('data-test-url') || '/admin/settings/test-gemini', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': getCSRFToken() },
          body: JSON.stringify({
            api_key: document.getElementById('gemini_api_key')?.value || '',
            model: document.getElementById('gemini_model')?.value || '',
          }),
        });
        const data = await res.json();
        if (!res.ok || !data.ok) throw new Error(data.error || `HTTP ${res.status}`);
        testGeminiStatus.textContent = `${data.message} (${data.model})`;
        testGeminiStatus.className = 'mt-1.5 text-xs text-success';
      } catch (err) {
        testGeminiStatus.textContent = `Failed: ${err.message}`;
        testGeminiStatus.className = 'field-error';
      } finally {
        testGeminiBtn.disabled = false;
      }
    });
  }

  // 10. AI Copywriter Modal (<dialog>)
  const aiDialog = document.getElementById('ai-copywriter-dialog');
  if (aiDialog && typeof aiDialog.showModal === 'function') {
    const aiAction = document.getElementById('ai-action');
    const aiLang = document.getElementById('ai-language');
    const aiInstr = document.getElementById('ai-instructions');
    const aiOutput = document.getElementById('ai-output');
    const aiGenBtn = document.getElementById('ai-generate-btn');
    const aiApplyBtn = document.getElementById('ai-apply-btn');
    const aiStatus = document.getElementById('ai-status');
    const aiErr = document.getElementById('ai-error');
    let activeTarget = null;
    let activeSource = null;
    let activeTitleEl = null;
    let activeContext = 'blog_post';

    document.addEventListener('click', (e) => {
      const btn = e.target.closest('[data-ai-trigger]');
      if (!btn) return;
      const scope = btn.getAttribute('data-ai-closest') ? btn.closest(btn.getAttribute('data-ai-closest')) : document;
      activeTarget = scope?.querySelector(btn.getAttribute('data-ai-target')) || null;
      activeSource = btn.getAttribute('data-ai-source') ? scope?.querySelector(btn.getAttribute('data-ai-source')) : activeTarget;
      activeTitleEl = btn.getAttribute('data-ai-title-source') ? scope?.querySelector(btn.getAttribute('data-ai-title-source')) : null;
      activeContext = btn.getAttribute('data-ai-context') || 'blog_post';
      if (aiAction) aiAction.value = btn.getAttribute('data-ai-action') || (activeTarget?.value.trim() ? 'polish' : 'draft');
      if (aiOutput) aiOutput.value = '';
      if (aiApplyBtn) aiApplyBtn.disabled = true;
      if (aiErr) { aiErr.textContent = ''; aiErr.classList.add('hidden'); }
      if (aiStatus) aiStatus.textContent = '';
      aiDialog.showModal();
    });

    const closeAI = () => aiDialog.close();
    document.getElementById('ai-close-btn')?.addEventListener('click', closeAI);
    document.getElementById('ai-cancel-btn')?.addEventListener('click', closeAI);

    aiGenBtn?.addEventListener('click', async () => {
      aiGenBtn.disabled = true;
      if (aiErr) aiErr.classList.add('hidden');
      if (aiStatus) aiStatus.textContent = 'Generating with Gemini...';
      try {
        const res = await fetch('/admin/ai/copywrite', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': getCSRFToken() },
          body: JSON.stringify({
            context: activeContext,
            action: aiAction?.value || 'draft',
            language: aiLang?.value || 'auto',
            title: activeTitleEl?.value || '',
            draft_text: (activeSource || activeTarget)?.value || '',
            instructions: aiInstr?.value || '',
          }),
        });
        const data = await res.json();
        if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
        if (aiOutput) aiOutput.value = data.text || '';
        if (aiApplyBtn) aiApplyBtn.disabled = !(data.text && data.text.trim());
        if (aiStatus) aiStatus.textContent = `Ready (${data.model || 'gemini'})`;
      } catch (err) {
        if (aiErr) { aiErr.textContent = err.message; aiErr.classList.remove('hidden'); }
        if (aiStatus) aiStatus.textContent = '';
      } finally {
        aiGenBtn.disabled = false;
      }
    });

    aiOutput?.addEventListener('input', () => {
      if (aiApplyBtn) aiApplyBtn.disabled = !aiOutput.value.trim();
    });

    aiApplyBtn?.addEventListener('click', () => {
      if (activeTarget && aiOutput) {
        activeTarget.value = aiOutput.value;
        activeTarget.dispatchEvent(new Event('input', { bubbles: true }));
        closeAI();
        activeTarget.focus();
      }
    });
  }
})();
