// camera check in (demo, not real face recognition).
// enroll saves a 16x16 gray picture of the face as numbers.
// check in compares the camera with every saved one (cosine similarity)
// and marks the closest one present if it is close enough
(function () {
  const $ = (id) => document.getElementById(id);
  const video = $('cameraVideo');
  const canvas = $('captureCanvas');
  const feedback = $('cameraFeedback');
  const roster = JSON.parse($('rosterData').textContent || '[]') || [];
  const MATCH_THRESHOLD = 0.95;
  let stream = null;

  function show(message, ok) {
    feedback.textContent = message;
    feedback.className = 'alert ' + (ok ? 'alert-ok' : 'alert-bad');
  }

  async function post(url, body) {
    const res = await fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify(body),
    });
    const out = await res.json().catch(() => ({ error: 'Unexpected server response.' }));
    if (!res.ok || !out.ok) throw new Error(out.error || 'Request failed.');
    return out;
  }

  // 256 numbers 0..1, one per pixel of 16x16
  function signature() {
    if (!stream || video.readyState < 2) return null;
    const ctx = canvas.getContext('2d', { willReadFrequently: true });
    ctx.drawImage(video, 0, 0, 16, 16);
    const px = ctx.getImageData(0, 0, 16, 16).data;
    const out = [];
    for (let i = 0; i < px.length; i += 4) {
      out.push(Number(((px[i] * 0.299 + px[i + 1] * 0.587 + px[i + 2] * 0.114) / 255).toFixed(4)));
    }
    return out;
  }

  function similarity(a, b) {
    let dot = 0, na = 0, nb = 0;
    for (let i = 0; i < a.length; i++) { dot += a[i] * b[i]; na += a[i] * a[i]; nb += b[i] * b[i]; }
    return na && nb ? dot / Math.sqrt(na * nb) : 0;
  }

  $('startCameraBtn').addEventListener('click', async () => {
    if (!navigator.mediaDevices?.getUserMedia) {
      show('This browser cannot use the camera (it needs HTTPS or localhost).', false);
      return;
    }
    try {
      stream = await navigator.mediaDevices.getUserMedia({ video: true, audio: false });
      video.srcObject = stream;
      video.classList.remove('hidden');
      $('cameraPlaceholder').classList.add('hidden');
      $('cameraStatus').textContent = 'Camera on';
    } catch (err) {
      show('Could not open the camera: ' + err.message, false);
    }
  });

  $('enrollBtn').addEventListener('click', async () => {
    const id = Number($('enrollStudent').value);
    const sig = signature();
    if (!sig) return show('Start the camera first.', false);
    try {
      await post('/attendance/face/enroll', { student_id: id, signature: sig });
      const student = roster.find((s) => s.id === id);
      if (student) student.face_signature = JSON.stringify(sig);
      $('enrolled-' + id).textContent = 'saved';
      $('enrolled-' + id).className = 'badge badge-ok';
      show('Face saved for ' + (student ? student.name : 'student') + '.', true);
    } catch (err) {
      show(err.message, false);
    }
  });

  $('matchBtn').addEventListener('click', async () => {
    const live = signature();
    if (!live) return show('Start the camera first.', false);

    let best = null, bestScore = 0;
    for (const s of roster) {
      if (!s.face_signature) continue;
      const score = similarity(live, JSON.parse(s.face_signature));
      if (score > bestScore) { best = s; bestScore = score; }
    }
    if (!best || bestScore < MATCH_THRESHOLD) {
      return show('Nobody of this class matched (closest was ' + (bestScore * 100).toFixed(1) + '% alike).', false);
    }
    try {
      const out = await post('/attendance/check-in', { student_id: best.id, method: 'camera' });
      $('status-' + best.id).textContent = out.status + ' · ' + out.method;
      $('status-' + best.id).className = 'badge badge-ok';
      show(out.student + ': ' + out.status + ' (' + (bestScore * 100).toFixed(1) + '% alike).', true);
    } catch (err) {
      show(err.message, false);
    }
  });
})();
