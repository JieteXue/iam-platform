/* Registration: the email field holds only the local part; the domain is a
   static label pinned to the right edge and appended to the value on submit. */
(function () {
  var DOMAIN = '@example.edu';

  function init() {
    var form = document.getElementById('kc-register-form');
    if (!form) return;
    var input = form.querySelector('input#email');
    if (!input || input.dataset.domainInit) return;
    input.dataset.domainInit = '1';

    input.setAttribute('placeholder', 'name');
    input.removeAttribute('autocomplete');

    // Some templates render <input class="pf-v5-c-form-control">; wrap it so a
    // suffix can sit inside the same rounded field.
    var holder = input.closest('.iam-email-field');
    if (!holder) {
      holder = document.createElement('span');
      holder.className = 'pf-v5-c-form-control iam-email-field';
      input.parentNode.insertBefore(holder, input);
      holder.appendChild(input);
      input.classList.remove('pf-v5-c-form-control');
    }

    if (!holder.querySelector('.iam-email-domain')) {
      var suffix = document.createElement('span');
      suffix.className = 'iam-email-domain';
      suffix.textContent = DOMAIN;
      holder.appendChild(suffix);
    }

    form.addEventListener('submit', function () {
      var value = (input.value || '').trim();
      if (!value) return;
      var at = value.indexOf('@');
      input.value = (at >= 0 ? value.slice(0, at) : value) + DOMAIN;
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
