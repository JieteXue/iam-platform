/* Registration: the field only holds the local part; the domain is drawn by
   CSS on the right and appended when the form is submitted. */
(function () {
  var DOMAIN = '@example.edu';

  function init() {
    var form = document.getElementById('kc-register-form');
    if (!form) return;
    var email = form.querySelector('input#email');
    if (!email || email.dataset.domainInit) return;
    email.dataset.domainInit = '1';

    email.setAttribute('placeholder', 'name');
    email.setAttribute('autocomplete', 'username');

    form.addEventListener('submit', function () {
      var value = (email.value || '').trim();
      if (!value) return;
      if (value.indexOf('@') < 0) {
        email.value = value + DOMAIN;
      } else if (value.slice(-DOMAIN.length) !== DOMAIN) {
        var at = value.indexOf('@');
        email.value = value.slice(0, at) + DOMAIN;
      }
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
