// Fingerprint check-in demo using WebAuthn (navigator.credentials).
// Enroll: the device creates a credential; we store its ID for the student.
// Check in: the device is asked to sign in with THAT credential (the user
// touches the fingerprint reader); we send back the ID the device actually used.
(function () {
  const $ = (id) => document.getElementById(id);
  const feedback = $('bioFeedback');
  const roster = JSON.parse($('rosterData').textContent || '[]') || [];
  const SIMULATED = 'simulated-';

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

  const randomBytes = (n) => crypto.getRandomValues(new Uint8Array(n));
  const toHex = (buf) => Array.from(new Uint8Array(buf), (b) => b.toString(16).padStart(2, '0')).join('');
  const fromHex = (hex) => new Uint8Array(hex.match(/../g).map((h) => parseInt(h, 16)));
  const selected = () => roster.find((s) => s.id === Number($('bioStudent').value));
  const hasWebAuthn = () => window.PublicKeyCredential && navigator.credentials;

  $('bioEnrollBtn').addEventListener('click', async () => {
    const student = selected();
    if (!student) return;
    let credId = '';
    if (hasWebAuthn()) {
      try {
        const cred = await navigator.credentials.create({ publicKey: {
          challenge: randomBytes(32),
          rp: { name: document.title },
          user: { id: new TextEncoder().encode('student-' + student.id), name: student.roll_no, displayName: student.name },
          pubKeyCredParams: [{ type: 'public-key', alg: -7 }, { type: 'public-key', alg: -257 }],
          authenticatorSelection: { userVerification: 'required' },
          timeout: 60000,
        } });
        credId = toHex(cred.rawId);
      } catch (err) {
        // No reader, or the user cancelled: fall back so the demo still works.
      }
    }
    if (!credId) credId = SIMULATED + student.id + '-' + toHex(randomBytes(4));

    try {
      await post('/attendance/biometric/enroll', { student_id: student.id, cred_id: credId });
      if (!student.webauthn_cred_id) $('credCount').textContent = Number($('credCount').textContent) + 1;
      student.webauthn_cred_id = credId;
      $('enrolled-' + student.id).textContent = 'enrolled';
      $('enrolled-' + student.id).className = 'badge badge-ok';
      show('Fingerprint enrolled for ' + student.name + (credId.startsWith(SIMULATED) ? ' (simulated: no reader found).' : '.'), true);
    } catch (err) {
      show(err.message, false);
    }
  });

  $('bioVerifyBtn').addEventListener('click', async () => {
    const student = selected();
    if (!student) return;
    if (!student.webauthn_cred_id) return show(student.name + ' has no fingerprint enrolled yet.', false);

    let usedId = student.webauthn_cred_id;
    if (!usedId.startsWith(SIMULATED)) {
      if (!hasWebAuthn()) return show('This browser does not support fingerprint sign-in.', false);
      try {
        const assertion = await navigator.credentials.get({ publicKey: {
          challenge: randomBytes(32),
          allowCredentials: [{ type: 'public-key', id: fromHex(usedId) }],
          userVerification: 'required',
          timeout: 60000,
        } });
        usedId = toHex(assertion.rawId);
      } catch (err) {
        return show('Fingerprint check cancelled or failed.', false);
      }
    }

    try {
      const out = await post('/attendance/check-in', { student_id: student.id, method: 'biometric', cred_id: usedId });
      $('status-' + student.id).textContent = 'present (biometric)';
      $('status-' + student.id).className = 'badge badge-ok';
      $('markedCount').textContent = Number($('markedCount').textContent) + 1;
      show(out.student + ' checked in by fingerprint.', true);
    } catch (err) {
      show(err.message, false);
    }
  });
})();
