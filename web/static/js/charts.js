// bar chart of daily attendance on <canvas id="attendanceTrendChart">
// colors are read from the css variables so it works in light and dark mode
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

  const cssVar = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();

  function draw() {
    const dpr = window.devicePixelRatio || 1;
    // width of the card without its padding
    const box = getComputedStyle(canvas.parentElement);
    const width = (canvas.parentElement.clientWidth - parseFloat(box.paddingLeft) - parseFloat(box.paddingRight)) || 600;
    const height = 190;
    canvas.width = width * dpr;
    canvas.height = height * dpr;
    canvas.style.width = width + 'px';
    canvas.style.height = height + 'px';

    const ctx = canvas.getContext('2d');
    ctx.scale(dpr, dpr);
    ctx.clearRect(0, 0, width, height);

    const padLeft = 36, padRight = 8, padTop = 16, padBottom = 24;
    const chartW = width - padLeft - padRight;
    const chartH = height - padTop - padBottom;
    const muted = cssVar('--muted');

    // lines at 0, 50, 100 %
    ctx.font = '11px "Plex Sans", system-ui, sans-serif';
    ctx.textAlign = 'right';
    ctx.textBaseline = 'middle';
    [0, 50, 100].forEach((pct) => {
      const y = padTop + chartH - (pct / 100) * chartH;
      ctx.strokeStyle = cssVar('--border');
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(padLeft, y);
      ctx.lineTo(width - padRight, y);
      ctx.stroke();
      ctx.fillStyle = muted;
      ctx.fillText(pct + '%', padLeft - 6, y);
    });

    // one bar per day. light ink if ok, under 75% yellow, under 50% red
    const slotW = chartW / labels.length;
    const barW = Math.min(36, slotW * 0.6);
    labels.forEach((label, i) => {
      const rate = Math.max(0, Math.min(100, rates[i] || 0));
      const barH = (rate / 100) * chartH;
      const x = padLeft + i * slotW + (slotW - barW) / 2;
      const y = padTop + chartH - barH;

      ctx.fillStyle = rate >= 75 ? cssVar('--chart-bar') : rate >= 50 ? cssVar('--warn') : cssVar('--bad');
      // round top corners only (old browsers just get a square bar)
      if (ctx.roundRect) {
        ctx.beginPath();
        ctx.roundRect(x, y, barW, barH, [4, 4, 0, 0]);
        ctx.fill();
      } else {
        ctx.fillRect(x, y, barW, barH);
      }

      ctx.fillStyle = muted;
      ctx.textAlign = 'center';
      ctx.textBaseline = 'bottom';
      if (slotW > 30) ctx.fillText(Math.round(rate) + '%', x + barW / 2, y - 2);
      ctx.textBaseline = 'top';
      ctx.fillText(label, x + barW / 2, padTop + chartH + 6);
    });
  }

  draw();
  window.addEventListener('resize', draw);
  // redraw when the theme button is pressed
  new MutationObserver(draw).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
})();
