/* Resend cooldown on the "check your inbox" page.
 * The server has already sent one email; a second send is allowed after 60s.
 * The deadline lives in sessionStorage so reloading the page does not reset it.
 */
(function () {
  var WAIT_SECONDS = 60;
  var KEY = 'iam.verify.resendAt';
  var link = document.getElementById('iam-resend-link');
  var wait = document.getElementById('iam-resend-wait');
  if (!link || !wait) return;

  var timer = null;
  // The template ships "You can resend in {0}"; keep the part before it.
  var prefix = (wait.textContent || '').split('{0}')[0].trim() || 'You can resend in';

  function fmt(seconds) {
    var m = Math.floor(seconds / 60);
    var s = seconds % 60;
    return m + ':' + (s < 10 ? '0' + s : s);
  }

  function deadline() {
    var raw = Number(window.sessionStorage.getItem(KEY) || 0);
    return isFinite(raw) && raw > Date.now() ? raw : 0;
  }

  function render() {
    var left = Math.ceil((deadline() - Date.now()) / 1000);
    if (left > 0) {
      link.hidden = true;
      wait.hidden = false;
      wait.textContent = prefix + ' ' + fmt(left);
      if (!timer) {
        timer = window.setInterval(render, 1000);
      }
      return;
    }
    if (timer) {
      window.clearInterval(timer);
      timer = null;
    }
    window.sessionStorage.removeItem(KEY);
    wait.hidden = true;
    link.hidden = false;
    if (!link.dataset.ready) {
      link.dataset.ready = '1';
    }
  }

  link.addEventListener('click', function (event) {
    if (deadline()) {
      event.preventDefault();
      return;
    }
    window.sessionStorage.setItem(KEY, String(Date.now() + WAIT_SECONDS * 1000));
    // Let the link navigate; the next page reload will show the countdown.
    window.setTimeout(render, 0);
  });

  render();
})();
