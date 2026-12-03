// Renders a clean 7-day attendance bar chart on <canvas id="attendanceTrendChart">.
(function () {
  const canvas = document.getElementById('attendanceTrendChart');
  if (!canvas) return;

  let labels = [];
  let rates = [];
  try {
    labels = JSON.parse(canvas.dataset.labels || '[]') || [];
    rates = JSON.parse(canvas.dataset.rates || '[]') || [];
  } catch (e) {
    return;
  }

  if (!labels.length) return;

  function draw() {
    const dpr = window.devicePixelRatio || 1;
    const width = canvas.parentElement.clientWidth || 600;
    const height = 180;
    canvas.width = width * dpr;
    canvas.height = height * dpr;
    canvas.style.width = width + 'px';
    canvas.style.height = height + 'px';

    const ctx = canvas.getContext('2d');
    ctx.scale(dpr, dpr);
    ctx.clearRect(0, 0, width, height);

    const padLeft = 36;
    const padRight = 12;
    const padTop = 16;
    const padBottom = 26;
    const chartW = width - padLeft - padRight;
    const chartH = height - padTop - padBottom;

    // Horizontal gridlines (0%, 50%, 100%)
    ctx.font = '500 11px Inter, sans-serif';
    ctx.textAlign = 'right';
    ctx.textBaseline = 'middle';
    [0, 50, 100].forEach((pct) => {
      const y = padTop + chartH - (pct / 100) * chartH;
      ctx.strokeStyle = '#1e293b';
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(padLeft, y);
      ctx.lineTo(width - padRight, y);
      ctx.stroke();

      ctx.fillStyle = '#64748b';
      ctx.fillText(pct + '%', padLeft - 6, y);
    });

    // Bars
    const slotW = chartW / labels.length;
    const barW = Math.min(44, slotW * 0.55);

    labels.forEach((label, i) => {
      const rate = Math.max(0, Math.min(100, rates[i] || 0));
      const barH = (rate / 100) * chartH;
      const x = padLeft + i * slotW + (slotW - barW) / 2;
      const y = padTop + chartH - barH;

      ctx.fillStyle = rate >= 75 ? '#2563eb' : rate >= 50 ? '#d97706' : '#dc2626';
      ctx.fillRect(x, y, barW, barH);

      // Value label above bar
      ctx.fillStyle = '#cbd5e1';
      ctx.textAlign = 'center';
      ctx.textBaseline = 'bottom';
      ctx.fillText(rate + '%', x + barW / 2, y - 3);

      // Date label below axis
      ctx.fillStyle = '#94a3b8';
      ctx.textBaseline = 'top';
      ctx.fillText(label, x + barW / 2, padTop + chartH + 6);
    });
  }

  draw();
  window.addEventListener('resize', draw);
})();
