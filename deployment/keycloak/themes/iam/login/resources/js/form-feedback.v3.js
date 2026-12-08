/* Submit feedback for the registration form.
   All durations live in IAM_TIMING so they can be tuned in one place. */
(function () {
  var IAM_TIMING = {
    snackbar: 2000, /* how long the toast stays */
    recover: 3000,  /* button stays grey; re-click allowed after this */
    fade: 400       /* how fast the colour comes back at the end */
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
    if (btn.dataset.cooling === '1') return;
    btn.dataset.cooling = '1';
    /* inline inset shadow: greys the button and beats every :hover rule */
    btn.style.transition = 'none';
    btn.style.boxShadow = 'inset 0 0 0 200px rgba(58, 63, 70, 0.92)';
    window.setTimeout(function () {
      btn.style.transition = 'box-shadow ' + IAM_TIMING.fade + 'ms ease';
      btn.style.boxShadow = 'inset 0 0 0 200px rgba(58, 63, 70, 0)';
      window.setTimeout(function () {
        btn.style.transition = '';
        btn.style.boxShadow = '';
      }, IAM_TIMING.fade);
      delete btn.dataset.cooling;
    }, IAM_TIMING.recover);
  }

  function onSubmit(event) {
    var form = event.target;
    if (!form || form.id !== 'kc-register-form') return;
    var btn = form.querySelector('.pf-v5-c-button.pf-m-primary');
    if (!btn) return;

    if (btn.dataset.cooling === '1') {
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

  document.addEventListener('submit', onSubmit, true);
})();
