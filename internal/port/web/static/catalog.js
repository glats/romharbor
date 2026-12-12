(function () {
  'use strict';

  var THEME_KEY = 'romharbor-theme';
  var JOBS_INTERVAL = 5000;
  var JOB_INTERVAL = 2000;
  var POLL_MISSES = 3;

  function storedTheme() {
    try {
      return window.localStorage.getItem(THEME_KEY);
    } catch (error) {
      return null;
    }
  }

  function storeTheme(theme) {
    try {
      window.localStorage.setItem(THEME_KEY, theme);
    } catch (error) {
      return;
    }
  }

  function systemTheme() {
    if (!window.matchMedia) {
      return 'light';
    }
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }

  function applyTheme(theme) {
    document.documentElement.setAttribute('data-theme', theme);
    var toggle = document.getElementById('theme-toggle');
    if (!toggle) {
      return;
    }
    var dark = theme === 'dark';
    toggle.setAttribute('aria-pressed', dark ? 'true' : 'false');
    toggle.setAttribute('aria-label', dark ? 'Switch to light theme' : 'Switch to dark theme');
  }

  function wireTheme() {
    var toggle = document.getElementById('theme-toggle');
    var current = document.documentElement.getAttribute('data-theme') || systemTheme();
    applyTheme(current);
    if (!toggle) {
      return;
    }
    toggle.addEventListener('click', function () {
      var next = document.documentElement.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
      applyTheme(next);
      storeTheme(next);
    });
    if (!window.matchMedia) {
      return;
    }
    var query = window.matchMedia('(prefers-color-scheme: dark)');
    var follow = function () {
      if (storedTheme() === null) {
        applyTheme(systemTheme());
      }
    };
    if (query.addEventListener) {
      query.addEventListener('change', follow);
    } else if (query.addListener) {
      query.addListener(follow);
    }
  }

  function element(tag, className, text) {
    var node = document.createElement(tag);
    if (className) {
      node.className = className;
    }
    if (text !== undefined && text !== null) {
      node.textContent = text;
    }
    return node;
  }

  function humanSize(bytes) {
    var units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB', 'EiB'];
    var value = Number(bytes) || 0;
    var unit = 0;
    while (value >= 1024 && unit < units.length - 1) {
      value = value / 1024;
      unit = unit + 1;
    }
    if (unit === 0) {
      return value + ' ' + units[0];
    }
    return value.toFixed(1) + ' ' + units[unit];
  }

  function jobPercent(job) {
    if (job.status === 'done') {
      return 100;
    }
    if (!job.total) {
      return 0;
    }
    var value = Math.round((job.downloaded / job.total) * 100);
    if (value < 0) {
      return 0;
    }
    if (value > 100) {
      return 100;
    }
    return value;
  }

  function jobPlatform(job) {
    if (!job.path) {
      return '';
    }
    var slash = job.path.indexOf('/');
    if (slash <= 0) {
      return '';
    }
    return job.path.slice(0, slash);
  }

  function jobElement(job) {
    var percent = jobPercent(job);
    var article = element('article', 'job');
    article.setAttribute('data-job-id', job.id);
    article.setAttribute('data-status', job.status);

    var head = element('div', 'job-head');
    head.appendChild(element('h3', 'job-title', job.title || job.id));
    head.appendChild(element('span', 'chip chip-' + job.status, job.status));
    article.appendChild(head);

    var platform = jobPlatform(job);
    if (platform) {
      article.appendChild(element('p', 'job-meta', platform));
    }

    var progress = element('div', 'progress');
    progress.setAttribute('role', 'progressbar');
    progress.setAttribute('aria-valuemin', '0');
    progress.setAttribute('aria-valuemax', '100');
    progress.setAttribute('aria-valuenow', String(percent));
    progress.setAttribute('aria-label', 'Progress of ' + (job.title || job.id));
    var bar = element('span', 'progress-bar');
    bar.style.width = percent + '%';
    progress.appendChild(bar);
    article.appendChild(progress);

    if (job.error) {
      article.appendChild(element('p', 'job-note', job.error));
    } else if (job.path) {
      var note = element('p', 'job-note');
      note.appendChild(document.createTextNode('Saved to '));
      note.appendChild(element('code', null, job.path));
      article.appendChild(note);
    } else if (job.total) {
      article.appendChild(element('p', 'job-note', humanSize(job.downloaded) + ' of ' + humanSize(job.total)));
    } else {
      article.appendChild(element('p', 'job-note', 'Waiting to start'));
    }
    if (job.status === 'done' && platform === 'psx') {
      readinessCards.push(readinessRefresh(article, job));
    }
    return article;
  }

  var readinessCards = [];
  var DESTINATION_LABELS = { knulli: 'Knulli', pcsx_rearmed: 'PCSX ReARMed', mednafen_psx_hw: 'Beetle PSX HW' };
  var STATUS_LABELS = {
    format_supported: 'format supported',
    format_unsupported: 'format not supported',
    requirements_missing: 'files missing',
    unknown: 'unknown'
  };

  function readinessElement(job, report) {
    var box = element('div', 'job-readiness');
    var summary = report.status === 'complete' ? 'Game files complete' :
      report.status === 'incomplete' ? 'Game files missing' : 'Completeness unknown';
    box.appendChild(element('p', 'job-note', summary + (report.reason ? ': ' + report.reason : '')));
    (report.missing_files || []).forEach(function (name) {
      box.appendChild(element('p', 'job-note', 'Missing file: ' + name));
    });
    (report.missing_discs || []).forEach(function (number) {
      box.appendChild(element('p', 'job-note', 'Missing disc ' + number));
    });
    var list = element('ul', 'job-compat');
    (report.compatibility || []).forEach(function (item) {
      var label = DESTINATION_LABELS[item.destination] || item.destination;
      var row = element('li', null, label + ': ' + (STATUS_LABELS[item.status] || item.status));
      row.setAttribute('title', item.reason + (item.gameplay_verified ? '' : ' Gameplay was not verified.'));
      list.appendChild(row);
    });
    if (list.childNodes.length) {
      box.appendChild(list);
      box.appendChild(element('p', 'job-note', 'Format support only. Gameplay is not verified.'));
    }
    if (report.bundle_ready) {
      var link = element('a', 'job-bundle', 'Download complete game (ZIP)');
      link.setAttribute('href', '/api/job/bundle?id=' + encodeURIComponent(job.id));
      link.setAttribute('download', '');
      box.appendChild(link);
    }
    return box;
  }

  function readinessRefresh(article, job) {
    var current = null;
    var pending = false;
    return function () {
      if (pending) {
        return;
      }
      pending = true;
      fetch('/api/job/readiness?id=' + encodeURIComponent(job.id), { cache: 'no-store' })
        .then(function (response) {
          if (!response.ok) {
            throw new Error('the readiness request failed');
          }
          return response.json();
        })
        .then(function (report) {
          if (!article.isConnected) {
            return;
          }
          var next = readinessElement(job, report);
          if (!current) {
            article.appendChild(next);
          } else if (!current.isEqualNode(next)) {
            article.replaceChild(next, current);
          } else {
            return;
          }
          current = next;
        })
        .catch(function () {
          return;
        })
        .finally(function () {
          pending = false;
        });
    };
  }

  function refreshReadiness(panel) {
    if (panel.getAttribute('data-open') === 'true') {
      readinessCards.forEach(function (refresh) { refresh(); });
    }
  }

  function renderJobs(jobs) {
    var list = document.getElementById('downloads-list');
    if (!list) {
      return;
    }
    readinessCards = [];
    list.textContent = '';
    if (!jobs.length) {
      list.appendChild(element('p', 'empty', 'No downloads yet.'));
    } else {
      jobs.forEach(function (job) {
        list.appendChild(jobElement(job));
      });
    }
    var active = jobs.filter(function (job) {
      return job.status === 'queued' || job.status === 'running';
    }).length;
    var count = document.getElementById('downloads-count');
    if (count) {
      count.textContent = String(active);
      count.setAttribute('data-active', active > 0 ? 'true' : 'false');
    }
  }

  var jobsETag = '';

  function refreshJobs() {
    if (document.hidden) {
      return;
    }
    var panel = document.getElementById('downloads-panel');
    if (!panel) {
      return;
    }
    refreshReadiness(panel);
    var headers = {};
    if (jobsETag) {
      headers['If-None-Match'] = jobsETag;
    }
    var jobsEndpoint = panel.getAttribute('data-jobs-endpoint') || '/api/jobs';
    fetch(jobsEndpoint, { headers: headers, cache: 'no-store' })
      .then(function (response) {
        if (response.status === 304) {
          return null;
        }
        if (!response.ok) {
          throw new Error('the jobs request failed');
        }
        var etag = response.headers.get('ETag');
        if (etag) {
          jobsETag = etag;
        }
        return response.json();
      })
      .then(function (payload) {
        if (!payload) {
          return;
        }
        renderJobs(payload.jobs || []);
        refreshReadiness(panel);
      })
      .catch(function () {
        return;
      });
  }

  function wireDownloads() {
    var panel = document.getElementById('downloads-panel');
    var toggle = document.getElementById('downloads-toggle');
    if (!panel || !toggle) {
      return;
    }
    var focusables = function () {
      return Array.prototype.filter.call(
        panel.querySelectorAll('a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])'),
        function (element) {
          return element.getClientRects().length > 0;
        }
      );
    };
    var open = function (state) {
      panel.setAttribute('data-open', state ? 'true' : 'false');
      toggle.setAttribute('aria-expanded', state ? 'true' : 'false');
      if (state) {
        panel.removeAttribute('inert');
        refreshJobs();
        var first = focusables()[0];
        if (first) {
          first.focus();
        }
      } else {
        panel.setAttribute('inert', '');
      }
    };
    open(false);
    toggle.addEventListener('click', function () {
      open(panel.getAttribute('data-open') !== 'true');
    });
    var close = document.querySelector('[data-close-downloads]');
    if (close) {
      close.addEventListener('click', function () {
        open(false);
        toggle.focus();
      });
    }
    document.addEventListener('keydown', function (event) {
      if (panel.getAttribute('data-open') !== 'true') {
        return;
      }
      if (event.key === 'Escape') {
        open(false);
        toggle.focus();
        return;
      }
      if (event.key !== 'Tab') {
        return;
      }
      var items = focusables();
      if (items.length === 0) {
        event.preventDefault();
        return;
      }
      var first = items[0];
      var last = items[items.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      } else if (!panel.contains(document.activeElement)) {
        event.preventDefault();
        first.focus();
      }
    });
    document.addEventListener('visibilitychange', function () {
      if (!document.hidden) {
        refreshJobs();
      }
    });
    window.setInterval(refreshJobs, JOBS_INTERVAL);
  }

  function setDownloadError(button, message) {
    var next = button.nextElementSibling;
    var current = next && next.classList.contains('dl-error') ? next : null;
    if (!message) {
      if (current) {
        current.remove();
      }
      return;
    }
    if (!current) {
      current = element('span', 'dl-error', '');
      current.setAttribute('role', 'alert');
      button.insertAdjacentElement('afterend', current);
    }
    current.textContent = message;
    button.setAttribute('data-state', 'failed');
  }

  function watch(button, job) {
    button.disabled = true;
    button.setAttribute('aria-busy', 'true');
    button.setAttribute('data-state', 'running');
    var misses = 0;
    var miss = function () {
      misses += 1;
      if (misses >= POLL_MISSES) {
        setDownloadError(button, 'Lost contact with the server. Still retrying\u2026');
      }
    };
    var timer = window.setInterval(function () {
      fetch('/api/job?id=' + encodeURIComponent(job.id), { cache: 'no-store' })
        .then(function (response) {
          if (!response.ok) {
            throw new Error('poll failed');
          }
          return response.json();
        })
        .then(function (state) {
          if (misses >= POLL_MISSES) {
            setDownloadError(button, '');
            button.setAttribute('data-state', 'running');
          }
          misses = 0;
          if (state.status === 'done' || state.status === 'failed') {
            window.clearInterval(timer);
            button.disabled = false;
            button.removeAttribute('aria-busy');
            button.setAttribute('data-state', state.status);
            if (state.status === 'failed') {
              setDownloadError(button, state.error || 'The download failed.');
            }
          }
          refreshJobs();
        })
        .catch(miss);
    }, JOB_INTERVAL);
  }

  function wireDownloadsButtons() {
    var buttons = document.querySelectorAll('button.dl');
    Array.prototype.forEach.call(buttons, function (button) {
      button.addEventListener('click', function () {
        button.disabled = true;
        button.setAttribute('aria-busy', 'true');
        setDownloadError(button, '');
        var accepted = false;
        fetch('/api/download', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ id: button.dataset.id })
        })
          .then(function (response) {
            accepted = response.ok;
            return response.json().catch(function () {
              return null;
            });
          })
          .then(function (job) {
            if (accepted && job && job.id) {
              watch(button, job);
            } else {
              button.disabled = false;
              button.removeAttribute('aria-busy');
              setDownloadError(button, (job && job.error) || 'The download could not start.');
            }
            refreshJobs();
          })
          .catch(function () {
            button.disabled = false;
            button.removeAttribute('aria-busy');
            setDownloadError(button, 'Network error. Try again.');
          });
      });
    });
  }

  function wireNavigationLoading() {
    var banner = document.getElementById('page-loading');
    var main = document.getElementById('main');
    if (!banner || !main) {
      return;
    }
    var text = banner.querySelector('.page-loading-text');
    var show = function (message) {
      text.textContent = message;
      banner.hidden = false;
      document.documentElement.classList.add('is-navigating');
      main.setAttribute('aria-busy', 'true');
    };
    var submitters = function (form) {
      return form.querySelectorAll('button[type="submit"]');
    };
    var forms = document.querySelectorAll('form.search, form.filters');
    Array.prototype.forEach.call(forms, function (form) {
      form.addEventListener('submit', function () {
        var field = form.querySelector('input[name="q"]');
        var typed = field ? field.value.trim() : '';
        if (form.classList.contains('search') && typed === '') {
          return;
        }
        var message = (form.dataset.loading || 'Loading\u2026').replace('%q', typed);
        Array.prototype.forEach.call(submitters(form), function (button) {
          button.disabled = true;
          button.setAttribute('aria-busy', 'true');
        });
        show(message);
      });
    });
    document.addEventListener('click', function (event) {
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
        return;
      }
      var link = event.target.closest ? event.target.closest('a.platform-link, .group-title a, a.see-all, .pagination a, a.notice-retry') : null;
      if (!link || link.target === '_blank') {
        return;
      }
      show('Loading\u2026');
    });
    window.addEventListener('pageshow', function (event) {
      if (!event.persisted) {
        return;
      }
      banner.hidden = true;
      document.documentElement.classList.remove('is-navigating');
      main.removeAttribute('aria-busy');
      Array.prototype.forEach.call(forms, function (form) {
        Array.prototype.forEach.call(submitters(form), function (button) {
          button.disabled = false;
          button.removeAttribute('aria-busy');
        });
      });
    });
  }

  function wireCovers() {
    Array.prototype.forEach.call(document.querySelectorAll('img.cover'), function (image) {
      function loaded() {
        image.classList.add('is-loaded');
      }
      function failed() {
        image.classList.add('is-failed');
      }
      image.addEventListener('load', loaded);
      image.addEventListener('error', failed);
      if (image.complete) {
        if (image.naturalWidth > 0) {
          loaded();
        } else {
          failed();
        }
      }
    });
  }

  wireTheme();
  wireCovers();
  wireNavigationLoading();
  wireDownloads();
  wireDownloadsButtons();
})();
