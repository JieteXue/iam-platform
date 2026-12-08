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
    btn.dataset.cooling = '1';
    btn.style.transition = 'none'; /* snap to grey, no fade-in */
    btn.classList.add('iam-cooling');
    void btn.offsetWidth;
    window.setTimeout(function () {
      btn.style.transition = 'filter ' + IAM_TIMING.fade + 'ms ease';
      btn.classList.remove('iam-cooling');
      window.setTimeout(function () {
        btn.style.transition = '';
      }, IAM_TIMING.fade);
      delete btn.dataset.cooling;
    }, IAM_TIMING.recover);
  }

  function init() {
    var form = document.getElementById('kc-register-form');
    if (!form || form.dataset.feedbackInit) return;
    form.dataset.feedbackInit = '1';

    var btn = form.querySelector('button[type="submit"], .pf-v5-c-button.pf-m-primary');
    if (!btn) return;

    form.addEventListener(
      'click',
      function (event) {
        var target = event.target;
        if (!target || !btn.contains(target)) return;

        if (btn.dataset.cooling === '1') {
          event.preventDefault();
          event.stopPropagation();
          return;
        }

        cool(btn);

        var missing = missingFields(form);
        if (missing.length) {
          event.preventDefault();
          event.stopPropagation();
          toast('Please fill in the required fields');
        }
      },
      true
    );
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
