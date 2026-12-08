/* Submit feedback for the registration form.
   All durations live in IAM_TIMING so they can be tuned in one place. */
(function () {
  var IAM_TIMING = {
    snackbar: 2000, /* how long the toast stays */
    recover: 3000,  /* button stays grey / disabled; re-click after this */
    fade: 400       /* colour transition when it comes back */
  };
  window.IAM_TIMING = IAM_TIMING;

  var REQUIRED = ['username', 'password', 'password-confirm', 'email', 'firstName', 'lastName', 'employeeId'];

  function toast(message) {
    var el = document.querySelector('.iam-snackbar');
    if (!el) {
      el = document.createElement('div');
      el.className = 'iam-snackbar';
      document.body.appendChild(el);
    }
    el.textContent = message;
    el.classList.add('show');
    window.clearTimeout(el._timer);
    el._timer = window.setTimeout(function () {
      el.classList.remove('show');
    }, IAM_TIMING.snackbar);
  }

  function missingFields(form) {
    return REQUIRED.filter(function (id) {
      var input = form.querySelector('input#' + id);
      return input && !String(input.value || '').trim();
    });
  }

  function cool(btn) {
    if (btn.dataset.until) return;
    var until = Date.now() + IAM_TIMING.recover;
    btn.dataset.until = String(until);
    btn.style.transition = 'none'; /* no fade-in, no oscillation from hover */
    /* re-apply every frame so :hover and other rules cannot restore it */
    (function tick() {
      if (!document.contains(btn)) return;
      if (Date.now() < until) {
        btn.style.filter = 'grayscale(1) brightness(0.72)';
        window.requestAnimationFrame(tick);
      } else {
        btn.style.transition = 'filter ' + IAM_TIMING.fade + 'ms ease';
        btn.style.filter = '';
        window.setTimeout(function () {
          btn.style.transition = '';
        }, IAM_TIMING.fade);
        delete btn.dataset.until;
      }
    })();
  }

  function onClick(event) {
    var target = event.target;
    if (!target || !target.closest) return;
    var btn = target.closest('.pf-v5-c-button.pf-m-primary');
    if (!btn) return;
    var form = btn.closest('form');
    if (!form || form.id !== 'kc-register-form') return;

    if (btn.dataset.until) {
      event.preventDefault();
      event.stopPropagation();
      return;
    }

    var missing = missingFields(form);
    cool(btn);

    if (missing.length) {
      event.preventDefault();
      event.stopPropagation();
      toast('Please fill in the required fields');
    }
  }

  document.addEventListener('click', onClick, true);
})();
