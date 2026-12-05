// student checks in: face (camera) or fingerprint (webauthn).
// the server compares with the saved one, this file only reads the camera / reader
(function () {
  const $ = (id) => document.getElementById(id);
  const box = $('checkin');
  const feedback = $('checkinFeedback');
  const video = $('cameraVideo');
  const canvas = $('captureCanvas');
  const SIMULATED = 'simulated-';
  let stream = null;

  function show(message, ok) {
    feedback.textContent = message;
    feedback.className = 'alert ' + (ok ? 'alert-ok' : 'alert-bad');
  }

  // done: reload so the page shows the new status from the server
  function done(message) {
    location.href = '/my-attendance?msg=' + encodeURIComponent(message);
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

  // ---- face ----

  // 256 numbers 0..1, one per pixel of a 16x16 grey picture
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

  $('startCameraBtn').addEventListener('click', async () => {
    if (!navigator.mediaDevices?.getUserMedia) {
      return show('This browser cannot use the camera (it needs HTTPS or localhost).', false);
    }
    try {
      stream = await navigator.mediaDevices.getUserMedia({ video: true, audio: false });
      video.srcObject = stream;
      video.classList.remove('hidden');
      $('cameraPlaceholder').classList.add('hidden');
    } catch (err) {
      show('Could not open the camera: ' + err.message, false);
    }
  });

  $('faceSaveBtn')?.addEventListener('click', async () => {
    const sig = signature();
    if (!sig) return show('Start the camera first.', false);
    try {
      await post('/my-attendance/face', { signature: sig });
      done('Face saved. Now press "Check in with face".');
    } catch (err) {
      show(err.message, false);
    }
  });

  $('faceCheckInBtn')?.addEventListener('click', async () => {
    const sig = signature();
    if (!sig) return show('Start the camera first.', false);
    try {
      const out = await post('/my-attendance/check-in', { method: 'camera', signature: sig });
      done('Checked in: you are marked ' + out.status + '.');
    } catch (err) {
      show(err.message, false);
    }
  });

  // ---- fingerprint ----

  const randomBytes = (n) => crypto.getRandomValues(new Uint8Array(n));
  const toHex = (buf) => Array.from(new Uint8Array(buf), (b) => b.toString(16).padStart(2, '0')).join('');
  const fromHex = (hex) => new Uint8Array(hex.match(/../g).map((h) => parseInt(h, 16)));
  const hasWebAuthn = () => window.PublicKeyCredential && navigator.credentials;

  $('fingerSaveBtn')?.addEventListener('click', async () => {
    let credId = '';
    if (hasWebAuthn()) {
      try {
        const cred = await navigator.credentials.create({ publicKey: {
          challenge: randomBytes(32),
          rp: { name: document.title },
          user: { id: new TextEncoder().encode('student-' + box.dataset.student), name: box.dataset.user, displayName: box.dataset.name },
          pubKeyCredParams: [{ type: 'public-key', alg: -7 }, { type: 'public-key', alg: -257 }],
          authenticatorSelection: { userVerification: 'required' },
          timeout: 60000,
        } });
        credId = toHex(cred.rawId);
      } catch (err) {
        // no reader or cancelled. the server only takes a pretend one in demo mode
      }
    }
    if (!credId) credId = SIMULATED + box.dataset.student + '-' + toHex(randomBytes(4));
    try {
      await post('/my-attendance/fingerprint', { cred_id: credId });
      done('Fingerprint set up' + (credId.startsWith(SIMULATED) ? ' (pretend reader, demo only)' : '') + '. Now press "Check in with fingerprint".');
    } catch (err) {
      show(err.message, false);
    }
  });

  $('fingerCheckInBtn')?.addEventListener('click', async () => {
    let usedId = box.dataset.finger;
    if (!usedId.startsWith(SIMULATED)) {
      if (!hasWebAuthn()) return show('This browser cannot use a fingerprint reader.', false);
      try {
        const assertion = await navigator.credentials.get({ publicKey: {
          challenge: randomBytes(32),
          allowCredentials: [{ type: 'public-key', id: fromHex(usedId) }],
          userVerification: 'required',
          timeout: 60000,
        } });
        usedId = toHex(assertion.rawId);
      } catch (err) {
        return show('Fingerprint check was cancelled or failed. Try again, or ask your teacher.', false);
      }
    }
    try {
      const out = await post('/my-attendance/check-in', { method: 'biometric', cred_id: usedId });
      done('Checked in: you are marked ' + out.status + '.');
    } catch (err) {
      show(err.message, false);
    }
  });
})();
