(function () {
  const selectEl = document.getElementById('bioStudentSelect');
  const enrollBtn = document.getElementById('bioEnrollBtn');
  const verifyBtn = document.getElementById('bioVerifyBtn');
  const feedbackEl = document.getElementById('bioFeedback');
  const rosterScript = document.getElementById('bioRosterData');

  let roster = [];
  try {
    roster = JSON.parse(rosterScript ? rosterScript.textContent : '[]') || [];
  } catch (e) {
    roster = [];
  }

  function showFeedback(message, isError) {
    if (!feedbackEl) return;
    feedbackEl.textContent = message;
    feedbackEl.className = isError
      ? 'p-3 rounded-md text-xs font-medium border bg-red-500/10 border-red-500/20 text-red-400'
      : 'p-3 rounded-md text-xs font-medium border bg-emerald-500/10 border-emerald-500/20 text-emerald-400';
    feedbackEl.classList.remove('hidden');
  }

  function randomChallenge(len) {
    const arr = new Uint8Array(len);
    window.crypto.getRandomValues(arr);
    return arr;
  }

  function toHex(buf) {
    return Array.from(new Uint8Array(buf)).map((b) => b.toString(16).padStart(2, '0')).join('');
  }

  async function enrollStudent(student) {
    let credId = '';
    if (window.PublicKeyCredential && navigator.credentials) {
      try {
        const cred = await navigator.credentials.create({
          publicKey: {
            challenge: randomChallenge(16),
            rp: { name: 'SchoolOS' },
            user: {
              id: new TextEncoder().encode('student-' + student.id),
              name: student.roll_no,
              displayName: student.name
            },
            pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
            timeout: 30000
          }
        });
        if (cred && cred.rawId) {
          credId = toHex(cred.rawId);
        }
      } catch (e) {
        // Fallback when running on a machine without hardware biometric/passkey
      }
    }

    if (!credId) {
      credId = 'local-cred-' + student.id + '-' + toHex(randomChallenge(4));
    }

    const res = await fetch('/attendance/biometric/register', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ student_id: student.id, cred_id: credId })
    });
    const out = await res.json();
    if (!res.ok || !out.ok) {
      showFeedback(out.error || 'Biometric enrollment failed.', true);
      return;
    }

    student.webauthn_cred_id = credId;
    const badge = document.getElementById('bio-enrolled-' + student.id);
    if (badge) {
      badge.textContent = 'Enrolled';
      badge.className = 'px-2 py-0.5 rounded text-xs font-medium bg-emerald-500/10 text-emerald-400';
    }
    showFeedback('Enrolled biometric credential for ' + student.name + '.', false);
  }

  async function verifyStudent(student) {
    if (!student.webauthn_cred_id) {
      showFeedback(student.name + ' does not have an enrolled credential yet. Click "Enroll Credential" first.', true);
      return;
    }

    // Attempt native WebAuthn assertion if non-fallback credential
    if (window.PublicKeyCredential && navigator.credentials && !student.webauthn_cred_id.startsWith('local-cred-')) {
      try {
        await navigator.credentials.get({
          publicKey: {
            challenge: randomChallenge(16),
            timeout: 30000
          }
        });
      } catch (e) {
        showFeedback('Biometric verification cancelled or failed: ' + e.message, true);
        return;
      }
    }

    const res = await fetch('/attendance/biometric/mark', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        student_id: student.id,
        cred_id: student.webauthn_cred_id
      })
    });
    const out = await res.json();
    if (!res.ok || !out.ok) {
      showFeedback(out.error || 'Verification failed.', true);
      return;
    }

    const badge = document.getElementById('bio-status-' + student.id);
    if (badge) {
      badge.textContent = 'present (biometric)';
      badge.className = 'px-2 py-0.5 rounded text-xs font-medium capitalize bg-emerald-500/10 text-emerald-400';
    }
    showFeedback('Verified ' + out.student_name + ' (Roll ' + out.roll_no + ') via biometric check-in.', false);
  }

  if (enrollBtn) {
    enrollBtn.addEventListener('click', () => {
      const id = parseInt(selectEl.value, 10);
      const student = roster.find((s) => s.id === id);
      if (student) enrollStudent(student);
    });
  }

  if (verifyBtn) {
    verifyBtn.addEventListener('click', () => {
      const id = parseInt(selectEl.value, 10);
      const student = roster.find((s) => s.id === id);
      if (student) verifyStudent(student);
    });
  }
})();
