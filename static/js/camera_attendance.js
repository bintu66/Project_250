(function () {
  const video = document.getElementById('cameraVideo');
  const placeholder = document.getElementById('cameraPlaceholder');
  const canvas = document.getElementById('captureCanvas');
  const statusEl = document.getElementById('cameraStatus');
  const feedbackEl = document.getElementById('cameraFeedback');
  const startBtn = document.getElementById('startCameraBtn');
  const enrollBtn = document.getElementById('enrollFaceBtn');
  const matchBtn = document.getElementById('matchCheckinBtn');
  const enrollSelect = document.getElementById('enrollStudentSelect');
  const rosterScript = document.getElementById('cameraRosterData');

  let roster = [];
  try {
    roster = JSON.parse(rosterScript ? rosterScript.textContent : '[]') || [];
  } catch (e) {
    roster = [];
  }

  let stream = null;

  function showFeedback(message, isError) {
    if (!feedbackEl) return;
    feedbackEl.textContent = message;
    feedbackEl.className = isError
      ? 'p-3 rounded-md text-xs font-medium border bg-red-500/10 border-red-500/20 text-red-400'
      : 'p-3 rounded-md text-xs font-medium border bg-emerald-500/10 border-emerald-500/20 text-emerald-400';
    feedbackEl.classList.remove('hidden');
  }

  // Samples a 16x16 grayscale vector from the live video frame
  function extractSignature() {
    if (!stream || !video || video.readyState < 2) {
      return null;
    }
    const ctx = canvas.getContext('2d');
    ctx.drawImage(video, 0, 0, 16, 16);
    const data = ctx.getImageData(0, 0, 16, 16).data;
    const vec = [];
    for (let i = 0; i < data.length; i += 4) {
      const gray = (data[i] * 0.299 + data[i + 1] * 0.587 + data[i + 2] * 0.114) / 255.0;
      vec.push(Number(gray.toFixed(4)));
    }
    return vec;
  }

  function cosineSimilarity(a, b) {
    if (!a || !b || a.length !== b.length) return 0;
    let dot = 0, magA = 0, magB = 0;
    for (let i = 0; i < a.length; i++) {
      dot += a[i] * b[i];
      magA += a[i] * a[i];
      magB += b[i] * b[i];
    }
    if (magA === 0 || magB === 0) return 0;
    return dot / (Math.sqrt(magA) * Math.sqrt(magB));
  }

  async function markStudentPresent(studentID) {
    const res = await fetch('/attendance/camera/mark', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ student_id: studentID })
    });
    const out = await res.json();
    if (!res.ok || !out.ok) {
      showFeedback(out.error || 'Failed to mark attendance.', true);
      return;
    }
    const badge = document.getElementById('cam-status-' + studentID);
    if (badge) {
      badge.textContent = 'present (camera)';
      badge.className = 'px-2 py-0.5 rounded text-xs font-medium capitalize bg-emerald-500/10 text-emerald-400';
    }
    showFeedback('Marked ' + out.student_name + ' (Roll ' + out.roll_no + ') present via camera.', false);
  }

  if (startBtn) {
    startBtn.addEventListener('click', async () => {
      if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
        showFeedback('Webcam API is not available in this browser.', true);
        return;
      }
      try {
        stream = await navigator.mediaDevices.getUserMedia({ video: true, audio: false });
        video.srcObject = stream;
        video.classList.remove('hidden');
        if (placeholder) placeholder.classList.add('hidden');
        if (statusEl) statusEl.textContent = 'Camera active';
      } catch (err) {
        showFeedback('Could not access camera: ' + err.message, true);
      }
    });
  }

  if (enrollBtn) {
    enrollBtn.addEventListener('click', async () => {
      const studentID = parseInt(enrollSelect.value, 10);
      if (!studentID) return;

      const sig = extractSignature();
      if (!sig) {
        showFeedback('Start the camera first so a frame can be captured.', true);
        return;
      }

      const token = JSON.stringify(sig);
      const res = await fetch('/attendance/camera/register', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ student_id: studentID, face_token: token })
      });
      const out = await res.json();
      if (!res.ok || !out.ok) {
        showFeedback(out.error || 'Enrollment failed.', true);
        return;
      }

      const item = roster.find((s) => s.id === studentID);
      if (item) item.face_token = token;

      const badge = document.getElementById('cam-enrolled-' + studentID);
      if (badge) {
        badge.textContent = 'Enrolled';
        badge.className = 'px-2 py-0.5 rounded text-xs font-medium bg-emerald-500/10 text-emerald-400';
      }
      showFeedback('Enrolled camera signature for selected student.', false);
    });
  }

  if (matchBtn) {
    matchBtn.addEventListener('click', async () => {
      const liveSig = extractSignature();
      if (!liveSig) {
        showFeedback('Start the camera first before scanning.', true);
        return;
      }

      let bestStudent = null;
      let bestScore = 0;

      for (const s of roster) {
        if (!s.face_token) continue;
        try {
          const storedSig = JSON.parse(s.face_token);
          const sim = cosineSimilarity(liveSig, storedSig);
          if (sim > bestScore) {
            bestScore = sim;
            bestStudent = s;
          }
        } catch (e) {
          // ignore malformed token
        }
      }

      if (!bestStudent || bestScore < 0.85) {
        showFeedback('No matching enrolled face found (best similarity: ' + (bestScore * 100).toFixed(1) + '%). Enroll a student first.', true);
        return;
      }

      await markStudentPresent(bestStudent.id);
    });
  }

  document.querySelectorAll('.manual-cam-mark').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const id = parseInt(btn.dataset.studentId, 10);
      if (id) await markStudentPresent(id);
    });
  });
})();
