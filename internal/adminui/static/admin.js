/* Kalorie Exercise Catalog Admin UI — standalone vanilla JS for //go:embed. */
(function () {
  'use strict';

  var SESSION_PW_KEY = 'kalorie-admin-pw';
  var THEME_KEY = 'kalorie-admin-theme';
  var SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

  var EQUIPMENT_OPTIONS = [
    { value: 'barbell', label: 'Barbell' },
    { value: 'dumbbell', label: 'Dumbbell' },
    { value: 'cable', label: 'Cable' },
    { value: 'machine', label: 'Machine' },
    { value: 'bodyweight', label: 'Bodyweight' },
    { value: 'smith_machine', label: 'Smith Machine' },
    { value: 'ez_bar', label: 'EZ Bar' },
    { value: 'kettlebell', label: 'Kettlebell' },
    { value: 'pull_up_bar', label: 'Pull-Up Bar' },
    { value: 'resistance_band', label: 'Resistance Band' },
    { value: 'trap_bar', label: 'Trap Bar' },
    { value: 'medicine_ball', label: 'Medicine Ball' },
    { value: 'other', label: 'Other' },
  ];

  var MUSCLE_GROUPS = [
    {
      group: 'Chest',
      muscles: [{ value: 'chest', label: 'Chest' }],
    },
    {
      group: 'Back',
      muscles: [
        { value: 'lats', label: 'Lats' },
        { value: 'upper_back', label: 'Upper Back' },
        { value: 'lower_back', label: 'Lower Back' },
        { value: 'traps', label: 'Traps' },
      ],
    },
    {
      group: 'Shoulders',
      muscles: [
        { value: 'front_delts', label: 'Front Delts' },
        { value: 'side_delts', label: 'Side Delts' },
        { value: 'rear_delts', label: 'Rear Delts' },
      ],
    },
    {
      group: 'Arms',
      muscles: [
        { value: 'biceps', label: 'Biceps' },
        { value: 'triceps', label: 'Triceps' },
        { value: 'forearms', label: 'Forearms' },
      ],
    },
    {
      group: 'Core',
      muscles: [
        { value: 'abs', label: 'Abs' },
        { value: 'obliques', label: 'Obliques' },
        { value: 'hip_flexors', label: 'Hip Flexors' },
      ],
    },
    {
      group: 'Legs',
      muscles: [
        { value: 'quads', label: 'Quads' },
        { value: 'hamstrings', label: 'Hamstrings' },
        { value: 'glutes', label: 'Glutes' },
        { value: 'adductors', label: 'Adductors' },
        { value: 'abductors', label: 'Abductors' },
        { value: 'calves', label: 'Calves' },
      ],
    },
  ];

  var EQUIPMENT_LABELS = {};
  EQUIPMENT_OPTIONS.forEach(function (opt) {
    EQUIPMENT_LABELS[opt.value] = opt.label;
  });

  var MUSCLE_LABELS = {};
  MUSCLE_GROUPS.forEach(function (grp) {
    grp.muscles.forEach(function (m) {
      MUSCLE_LABELS[m.value] = m.label;
    });
  });

  function formatLabel(value, map) {
    if (map && map[value]) return map[value];
    if (!value) return '';
    return String(value)
      .split('_')
      .map(function (w) {
        return w ? w.charAt(0).toUpperCase() + w.slice(1) : '';
      })
      .join(' ');
  }

  function slugify(text) {
    return String(text || '')
      .toLowerCase()
      .normalize('NFKD')
      .replace(/[\u0300-\u036f]/g, '')
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .replace(/-{2,}/g, '-')
      .slice(0, 100);
  }

  function normalizeExercise(raw) {
    return {
      id: String(raw && raw.id ? raw.id : ''),
      name: String(raw && raw.name ? raw.name : ''),
      equipment: String(raw && raw.equipment ? raw.equipment : ''),
      primary_muscle: String(raw && raw.primary_muscle ? raw.primary_muscle : ''),
      secondary_muscles: Array.isArray(raw && raw.secondary_muscles) ? raw.secondary_muscles.slice() : [],
      steps: Array.isArray(raw && raw.steps) ? raw.steps.slice() : [],
      aliases: Array.isArray(raw && raw.aliases) ? raw.aliases.slice() : [],
      created_at: raw && raw.created_at ? raw.created_at : null,
      updated_at: raw && raw.updated_at ? raw.updated_at : null,
    };
  }

  function sortExercises(list) {
    return list.sort(function (a, b) {
      return a.name.localeCompare(b.name, undefined, { sensitivity: 'base' });
    });
  }

  function formatTimestamp(iso) {
    if (!iso) return '';
    var d = new Date(iso);
    if (isNaN(d.getTime())) return String(iso);
    return d.toLocaleString(undefined, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: 'numeric',
      minute: '2-digit',
    });
  }

  // DOM References
  var el = {
    envPill: document.getElementById('env-pill'),
    lockHost: document.getElementById('lock-host'),
    btnRefresh: document.getElementById('btn-refresh'),
    btnLock: document.getElementById('btn-lock'),
    themeToggle: document.getElementById('theme-toggle'),
    iconSun: document.getElementById('icon-sun'),
    iconMoon: document.getElementById('icon-moon'),

    lockScreen: document.getElementById('lock-screen'),
    unlockForm: document.getElementById('unlock-form'),
    adminPassword: document.getElementById('admin-password'),
    togglePwBtn: document.getElementById('toggle-password-visibility'),
    pwEyeOpen: document.getElementById('pw-eye-open'),
    pwEyeClosed: document.getElementById('pw-eye-closed'),
    unlockError: document.getElementById('unlock-error'),
    btnUnlock: document.getElementById('btn-unlock'),

    workspace: document.getElementById('workspace'),
    exerciseCount: document.getElementById('exercise-count'),
    btnNewExercise: document.getElementById('btn-new-exercise'),
    searchInput: document.getElementById('search-input'),
    filterMuscle: document.getElementById('filter-muscle'),
    filterEquipment: document.getElementById('filter-equipment'),
    filterMeta: document.getElementById('filter-meta'),
    filterSummary: document.getElementById('filter-summary'),
    btnClearFilters: document.getElementById('btn-clear-filters'),
    exerciseList: document.getElementById('exercise-list'),
    listEmpty: document.getElementById('list-empty'),

    editorTitle: document.getElementById('editor-title'),
    editorModePill: document.getElementById('editor-mode-pill'),
    dirtyPill: document.getElementById('dirty-pill'),
    btnToggleJson: document.getElementById('btn-toggle-json'),
    jsonDrawer: document.getElementById('json-drawer'),
    jsonInput: document.getElementById('json-input'),
    jsonStatus: document.getElementById('json-status'),
    btnApplyJson: document.getElementById('btn-apply-json'),
    btnCloseJson: document.getElementById('btn-close-json'),

    formErrorBanner: document.getElementById('form-error-banner'),
    exerciseForm: document.getElementById('exercise-form'),
    fieldName: document.getElementById('field-name'),
    hintName: document.getElementById('hint-name'),
    fieldId: document.getElementById('field-id'),
    btnResetSlug: document.getElementById('btn-reset-slug'),
    hintId: document.getElementById('hint-id'),
    fieldEquipment: document.getElementById('field-equipment'),
    fieldPrimaryMuscle: document.getElementById('field-primary-muscle'),
    secondaryCount: document.getElementById('secondary-count'),
    secondaryGrid: document.getElementById('secondary-muscles-grid'),
    aliasesChips: document.getElementById('aliases-chips'),
    aliasInput: document.getElementById('alias-input'),
    btnAddAlias: document.getElementById('btn-add-alias'),
    hintAliases: document.getElementById('hint-aliases'),
    stepsCount: document.getElementById('steps-count'),
    stepsList: document.getElementById('steps-list'),
    btnAddStep: document.getElementById('btn-add-step'),
    metaRow: document.getElementById('meta-row'),
    metaCreated: document.getElementById('meta-created'),
    metaUpdated: document.getElementById('meta-updated'),
    btnSave: document.getElementById('btn-save'),
    btnReset: document.getElementById('btn-reset'),

    toastContainer: document.getElementById('toast-container'),
  };

  // Application State
  var state = {
    password: '',
    exercises: [],
    mode: 'create', // 'create' | 'edit'
    selectedId: null,
    slugAuto: true,
    dirty: false,
    secondaryMuscles: new Set(),
    aliases: [],
    steps: [],
    saving: false,
  };

  // Theme Setup
  function initTheme() {
    var root = document.documentElement;
    function systemPrefersDark() {
      return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
    }
    function isDark() {
      var explicit = root.getAttribute('data-theme');
      if (explicit === 'dark') return true;
      if (explicit === 'light') return false;
      return systemPrefersDark();
    }
    function syncIcons() {
      var dark = isDark();
      el.iconSun.style.display = dark ? 'block' : 'none';
      el.iconMoon.style.display = dark ? 'none' : 'block';
    }
    try {
      var stored = localStorage.getItem(THEME_KEY);
      if (stored === 'dark' || stored === 'light') {
        root.setAttribute('data-theme', stored);
      }
    } catch (e) {}
    syncIcons();
    el.themeToggle.addEventListener('click', function () {
      var next = isDark() ? 'light' : 'dark';
      root.setAttribute('data-theme', next);
      try {
        localStorage.setItem(THEME_KEY, next);
      } catch (e) {}
      syncIcons();
    });
  }

  // Environment Badge
  function initEnvironmentBadge() {
    var host = window.location.host || 'localhost';
    var hostname = (window.location.hostname || '').toLowerCase();
    var env = 'production';
    var label = 'Production';

    if (
      !hostname ||
      hostname === 'localhost' ||
      hostname === '127.0.0.1' ||
      hostname === '0.0.0.0' ||
      hostname === '::1' ||
      hostname.indexOf('192.168.') === 0 ||
      hostname.indexOf('10.') === 0
    ) {
      env = 'local';
      label = 'Local';
    } else if (hostname.indexOf('staging') !== -1 || hostname.indexOf('dev') !== -1) {
      env = 'staging';
      label = 'Staging';
    }

    el.envPill.setAttribute('data-env', env);
    el.envPill.textContent = label + ' (' + host + ')';
    el.envPill.title = 'Connected to ' + window.location.origin;
    el.lockHost.textContent = host;
  }

  // Populate Select Controls & Secondary Muscle Chips
  function populateEquipmentSelect(selectEl, placeholderLabel) {
    selectEl.textContent = '';
    var blank = document.createElement('option');
    blank.value = '';
    blank.textContent = placeholderLabel;
    selectEl.appendChild(blank);

    EQUIPMENT_OPTIONS.forEach(function (opt) {
      var o = document.createElement('option');
      o.value = opt.value;
      o.textContent = opt.label;
      selectEl.appendChild(o);
    });
  }

  function populateMuscleSelect(selectEl, placeholderLabel) {
    selectEl.textContent = '';
    var blank = document.createElement('option');
    blank.value = '';
    blank.textContent = placeholderLabel;
    selectEl.appendChild(blank);

    MUSCLE_GROUPS.forEach(function (grp) {
      var og = document.createElement('optgroup');
      og.label = grp.group;
      grp.muscles.forEach(function (m) {
        var o = document.createElement('option');
        o.value = m.value;
        o.textContent = m.label;
        og.appendChild(o);
      });
      selectEl.appendChild(og);
    });
  }

  function buildSecondaryMusclesGrid() {
    el.secondaryGrid.textContent = '';
    MUSCLE_GROUPS.forEach(function (grp) {
      var box = document.createElement('div');
      box.className = 'muscle-group-box';

      var lbl = document.createElement('div');
      lbl.className = 'muscle-group-label';
      lbl.textContent = grp.group;
      box.appendChild(lbl);

      var chips = document.createElement('div');
      chips.className = 'muscle-chips';

      grp.muscles.forEach(function (m) {
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'muscle-chip';
        btn.setAttribute('data-muscle', m.value);
        btn.setAttribute('aria-pressed', 'false');
        btn.textContent = m.label;
        btn.addEventListener('click', function () {
          if (btn.disabled) return;
          if (state.secondaryMuscles.has(m.value)) {
            state.secondaryMuscles.delete(m.value);
          } else {
            state.secondaryMuscles.add(m.value);
          }
          markDirty(true);
          syncSecondaryMuscleChips();
        });
        chips.appendChild(btn);
      });

      box.appendChild(chips);
      el.secondaryGrid.appendChild(box);
    });
  }

  function syncSecondaryMuscleChips() {
    var primary = el.fieldPrimaryMuscle.value;
    if (primary && state.secondaryMuscles.has(primary)) {
      state.secondaryMuscles.delete(primary);
    }

    var buttons = el.secondaryGrid.querySelectorAll('.muscle-chip');
    buttons.forEach(function (btn) {
      var val = btn.getAttribute('data-muscle');
      var isPrimary = val === primary;
      var isSelected = !isPrimary && state.secondaryMuscles.has(val);
      btn.disabled = isPrimary;
      btn.classList.toggle('selected', isSelected);
      btn.setAttribute('aria-pressed', isSelected ? 'true' : 'false');
    });

    var count = state.secondaryMuscles.size;
    el.secondaryCount.textContent = count + ' selected';
  }

  // Toast Notifications
  function showToast(message, type) {
    var toast = document.createElement('div');
    toast.className = 'toast';
    if (type) toast.setAttribute('data-type', type);
    toast.textContent = message;
    el.toastContainer.appendChild(toast);
    setTimeout(function () {
      if (toast.parentNode) toast.parentNode.removeChild(toast);
    }, 3400);
  }

  // API Client (Same-Origin)
  function apiRequest(method, path, body, overridePassword) {
    var token = typeof overridePassword === 'string' ? overridePassword : state.password;
    var headers = {
      Authorization: 'Bearer ' + token,
    };
    var options = {
      method: method,
      headers: headers,
    };
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json';
      options.body = JSON.stringify(body);
    }

    return fetch(path, options).then(function (response) {
      return response.text().then(function (text) {
        var json = null;
        if (text) {
          try {
            json = JSON.parse(text);
          } catch (e) {
            json = null;
          }
        }
        if (!response.ok) {
          var err = new Error((json && json.message) || 'Request failed (' + response.status + ')');
          err.status = response.status;
          err.code = json && json.code ? json.code : null;
          err.fields = json && Array.isArray(json.fields) ? json.fields : [];
          throw err;
        }
        return json;
      });
    });
  }

  // Auth / Session Lock & Unlock
  function showUnlockError(msg) {
    if (!msg) {
      el.unlockError.classList.add('hidden');
      el.unlockError.textContent = '';
      return;
    }
    el.unlockError.textContent = msg;
    el.unlockError.classList.remove('hidden');
  }

  function lockSession(reasonMessage) {
    state.password = '';
    state.exercises = [];
    state.selectedId = null;
    state.dirty = false;
    try {
      sessionStorage.removeItem(SESSION_PW_KEY);
    } catch (e) {}

    el.workspace.classList.add('hidden');
    el.btnRefresh.classList.add('hidden');
    el.btnLock.classList.add('hidden');
    el.lockScreen.classList.remove('hidden');
    el.adminPassword.value = '';
    showUnlockError(reasonMessage || '');
    el.adminPassword.focus();
  }

  function unlockWithPassword(password, silent) {
    el.btnUnlock.disabled = true;
    el.btnUnlock.textContent = 'Unlocking...';
    showUnlockError('');

    return apiRequest('GET', '/admin/exercises', undefined, password)
      .then(function (data) {
        if (!Array.isArray(data)) {
          throw new Error('Unexpected response format from /admin/exercises (expected JSON array).');
        }
        state.password = password;
        try {
          sessionStorage.setItem(SESSION_PW_KEY, password);
        } catch (e) {}

        state.exercises = sortExercises(data.map(normalizeExercise));

        el.lockScreen.classList.add('hidden');
        el.workspace.classList.remove('hidden');
        el.btnRefresh.classList.remove('hidden');
        el.btnLock.classList.remove('hidden');

        renderExerciseList();
        enterCreateMode(true);
        if (!silent) {
          showToast('Loaded ' + state.exercises.length + ' exercises', 'success');
        }
      })
      .catch(function (err) {
        if (err && err.status === 401) {
          try {
            sessionStorage.removeItem(SESSION_PW_KEY);
          } catch (e) {}
          if (!silent) {
            showUnlockError('Incorrect admin password.');
          }
          return;
        }
        if (!silent) {
          showUnlockError((err && err.message) || 'Could not reach the backend server.');
        }
      })
      .finally(function () {
        el.btnUnlock.disabled = false;
        el.btnUnlock.textContent = 'Unlock';
      });
  }

  function refreshCatalog() {
    el.btnRefresh.disabled = true;
    return apiRequest('GET', '/admin/exercises')
      .then(function (data) {
        if (!Array.isArray(data)) {
          throw new Error('Unexpected response format from /admin/exercises.');
        }
        state.exercises = sortExercises(data.map(normalizeExercise));
        renderExerciseList();
        updateLiveHints();
        showToast('Refreshed (' + state.exercises.length + ' exercises)', 'success');
      })
      .catch(function (err) {
        if (err && err.status === 401) {
          lockSession('Session expired or password rejected. Please unlock again.');
          return;
        }
        showToast((err && err.message) || 'Failed to refresh catalog', 'error');
      })
      .finally(function () {
        el.btnRefresh.disabled = false;
      });
  }

  // Catalog Browser & Filtering
  function getFilteredExercises() {
    var q = el.searchInput.value.trim().toLowerCase();
    var muscle = el.filterMuscle.value;
    var equipment = el.filterEquipment.value;

    return state.exercises.filter(function (ex) {
      if (muscle && ex.primary_muscle !== muscle) return false;
      if (equipment && ex.equipment !== equipment) return false;
      if (q) {
        var nameMatch = ex.name.toLowerCase().indexOf(q) !== -1;
        var idMatch = ex.id.toLowerCase().indexOf(q) !== -1;
        var aliasMatch = ex.aliases.some(function (a) {
          return a.toLowerCase().indexOf(q) !== -1;
        });
        if (!nameMatch && !idMatch && !aliasMatch) return false;
      }
      return true;
    });
  }

  function renderExerciseList() {
    var total = state.exercises.length;
    var filtered = getFilteredExercises();
    var hasFilter =
      el.searchInput.value.trim() !== '' ||
      el.filterMuscle.value !== '' ||
      el.filterEquipment.value !== '';

    el.exerciseCount.textContent = String(total);
    if (hasFilter) {
      el.filterMeta.classList.remove('hidden');
      el.filterSummary.textContent = 'Showing ' + filtered.length + ' of ' + total;
    } else {
      el.filterMeta.classList.add('hidden');
    }

    el.exerciseList.textContent = '';
    if (filtered.length === 0) {
      el.listEmpty.classList.remove('hidden');
      return;
    }
    el.listEmpty.classList.add('hidden');

    var frag = document.createDocumentFragment();
    filtered.forEach(function (ex) {
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'exercise-item';
      if (state.mode === 'edit' && state.selectedId === ex.id) {
        btn.classList.add('active');
        btn.setAttribute('aria-selected', 'true');
      } else {
        btn.setAttribute('aria-selected', 'false');
      }
      btn.setAttribute('role', 'option');

      var nameDiv = document.createElement('div');
      nameDiv.className = 'exercise-item-name';
      nameDiv.textContent = ex.name;
      btn.appendChild(nameDiv);

      var slugDiv = document.createElement('div');
      slugDiv.className = 'exercise-item-slug mono';
      slugDiv.textContent = ex.id;
      btn.appendChild(slugDiv);

      var tags = document.createElement('div');
      tags.className = 'exercise-item-tags';

      var mTag = document.createElement('span');
      mTag.className = 'mini-tag';
      mTag.textContent = formatLabel(ex.primary_muscle, MUSCLE_LABELS);
      tags.appendChild(mTag);

      var eqTag = document.createElement('span');
      eqTag.className = 'mini-tag';
      eqTag.textContent = formatLabel(ex.equipment, EQUIPMENT_LABELS);
      tags.appendChild(eqTag);

      if (ex.aliases.length > 0) {
        var aTag = document.createElement('span');
        aTag.className = 'mini-tag';
        aTag.textContent = ex.aliases.length + (ex.aliases.length === 1 ? ' alias' : ' aliases');
        tags.appendChild(aTag);
      }

      btn.appendChild(tags);
      btn.addEventListener('click', function () {
        if (state.mode === 'edit' && state.selectedId === ex.id) return;
        if (!confirmDiscardIfDirty()) return;
        enterEditMode(ex);
      });

      frag.appendChild(btn);
    });

    el.exerciseList.appendChild(frag);
  }

  // Editor Mode & Dirty Tracking
  function markDirty(isDirty) {
    state.dirty = Boolean(isDirty);
    el.dirtyPill.classList.toggle('hidden', !state.dirty);
  }

  function confirmDiscardIfDirty() {
    if (!state.dirty) return true;
    return window.confirm('You have unsaved changes. Discard them?');
  }

  function clearFormErrorBanner() {
    el.formErrorBanner.classList.add('hidden');
    el.formErrorBanner.textContent = '';
  }

  function showFormErrorBanner(message, fields) {
    el.formErrorBanner.textContent = '';
    var p = document.createElement('div');
    p.textContent = message || 'Could not save exercise.';
    el.formErrorBanner.appendChild(p);

    if (Array.isArray(fields) && fields.length > 0) {
      var ul = document.createElement('ul');
      fields.forEach(function (f) {
        var li = document.createElement('li');
        var strong = document.createElement('strong');
        strong.textContent = (f.field || 'field') + ': ';
        li.appendChild(strong);
        li.appendChild(document.createTextNode(f.problem || 'invalid'));
        ul.appendChild(li);
      });
      el.formErrorBanner.appendChild(ul);
    }

    el.formErrorBanner.classList.remove('hidden');
    el.formErrorBanner.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
  }

  function setHint(hintEl, message, kind) {
    if (!message) {
      hintEl.classList.add('hidden');
      hintEl.textContent = '';
      hintEl.removeAttribute('data-state');
      return;
    }
    hintEl.textContent = message;
    hintEl.setAttribute('data-state', kind || 'warn');
    hintEl.classList.remove('hidden');
  }

  function closeJsonDrawer() {
    el.jsonDrawer.classList.add('hidden');
    el.btnToggleJson.setAttribute('aria-expanded', 'false');
    setJsonStatus('', null);
  }

  function enterCreateMode(skipConfirm) {
    if (!skipConfirm && !confirmDiscardIfDirty()) return;
    state.mode = 'create';
    state.selectedId = null;
    state.slugAuto = true;
    state.secondaryMuscles = new Set();
    state.aliases = [];
    state.steps = [''];

    el.editorTitle.textContent = 'New Exercise';
    el.editorModePill.textContent = 'Create';
    el.editorModePill.className = 'mode-pill mode-create';
    el.btnSave.textContent = 'Create Exercise';

    el.fieldName.value = '';
    el.fieldId.value = '';
    el.fieldId.readOnly = false;
    el.btnResetSlug.classList.add('hidden');
    el.fieldEquipment.value = '';
    el.fieldPrimaryMuscle.value = '';
    el.aliasInput.value = '';
    el.metaRow.classList.add('hidden');

    closeJsonDrawer();
    clearFormErrorBanner();
    syncSecondaryMuscleChips();
    renderAliases();
    renderSteps();
    markDirty(false);
    updateLiveHints();
    renderExerciseList();
  }

  function enterEditMode(exercise) {
    state.mode = 'edit';
    state.selectedId = exercise.id;
    state.slugAuto = false;
    state.secondaryMuscles = new Set(exercise.secondary_muscles);
    state.aliases = exercise.aliases.slice();
    state.steps = exercise.steps.length > 0 ? exercise.steps.slice() : [''];

    el.editorTitle.textContent = exercise.name;
    el.editorModePill.textContent = 'Edit';
    el.editorModePill.className = 'mode-pill mode-edit';
    el.btnSave.textContent = 'Save Changes';

    el.fieldName.value = exercise.name;
    el.fieldId.value = exercise.id;
    el.fieldId.readOnly = true;
    el.btnResetSlug.classList.add('hidden');
    el.fieldEquipment.value = exercise.equipment;
    el.fieldPrimaryMuscle.value = exercise.primary_muscle;
    el.aliasInput.value = '';

    if (exercise.created_at || exercise.updated_at) {
      el.metaCreated.textContent = exercise.created_at
        ? 'Created: ' + formatTimestamp(exercise.created_at)
        : '';
      el.metaUpdated.textContent = exercise.updated_at
        ? 'Updated: ' + formatTimestamp(exercise.updated_at)
        : '';
      el.metaRow.classList.remove('hidden');
    } else {
      el.metaRow.classList.add('hidden');
    }

    closeJsonDrawer();
    clearFormErrorBanner();
    syncSecondaryMuscleChips();
    renderAliases();
    renderSteps();
    markDirty(false);
    updateLiveHints();
    renderExerciseList();
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }

  // Live Duplicate Detection
  function getAliasOwnerMap() {
    var map = {};
    state.exercises.forEach(function (ex) {
      if (state.mode === 'edit' && ex.id === state.selectedId) return;
      ex.aliases.forEach(function (a) {
        map[a.toLowerCase()] = ex;
      });
    });
    return map;
  }

  function updateLiveHints() {
    var nameVal = el.fieldName.value.trim();
    var idVal = el.fieldId.value.trim();

    // Name uniqueness check
    var nameDup = null;
    if (nameVal) {
      var lowerName = nameVal.toLowerCase();
      nameDup = state.exercises.find(function (ex) {
        if (state.mode === 'edit' && ex.id === state.selectedId) return false;
        return ex.name.toLowerCase() === lowerName;
      });
    }
    if (nameDup) {
      setHint(el.hintName, 'Already exists as "' + nameDup.name + '" (' + nameDup.id + ').', 'warn');
    } else {
      setHint(el.hintName, '', null);
    }

    // ID format & uniqueness check (Create mode)
    if (state.mode === 'create' && idVal) {
      if (!SLUG_RE.test(idVal)) {
        setHint(el.hintId, 'Use lowercase letters, numbers, and single hyphens (e.g. cable-face-pull).', 'error');
      } else {
        var idDup = state.exercises.find(function (ex) {
          return ex.id === idVal;
        });
        if (idDup) {
          setHint(el.hintId, 'ID "' + idVal + '" is already taken by "' + idDup.name + '".', 'warn');
        } else {
          setHint(el.hintId, '', null);
        }
      }
    } else {
      setHint(el.hintId, '', null);
    }

    // Alias conflict check
    var owners = getAliasOwnerMap();
    var conflicts = [];
    state.aliases.forEach(function (a) {
      if (owners[a]) {
        conflicts.push('"' + a + '" is already used by ' + owners[a].name);
      }
    });
    if (conflicts.length > 0) {
      setHint(el.hintAliases, 'Alias conflict: ' + conflicts.join('; ') + '.', 'warn');
    } else {
      setHint(el.hintAliases, '', null);
    }

    // Highlight conflicting chips
    var chips = el.aliasesChips.querySelectorAll('.alias-chip');
    chips.forEach(function (chip) {
      var val = chip.getAttribute('data-alias');
      chip.classList.toggle('conflict', Boolean(owners[val]));
    });
  }

  // Aliases Editor
  function addAliasesFromText(rawText) {
    var parts = String(rawText || '').split(',');
    var changed = false;
    parts.forEach(function (part) {
      var normalized = part.trim().toLowerCase();
      if (!normalized) return;
      if (state.aliases.indexOf(normalized) === -1) {
        state.aliases.push(normalized);
        changed = true;
      }
    });
    if (changed) {
      markDirty(true);
      renderAliases();
      updateLiveHints();
    }
    return changed;
  }

  function renderAliases() {
    el.aliasesChips.textContent = '';
    var owners = getAliasOwnerMap();

    state.aliases.forEach(function (alias, idx) {
      var chip = document.createElement('span');
      chip.className = 'alias-chip';
      chip.setAttribute('data-alias', alias);
      if (owners[alias]) chip.classList.add('conflict');

      var text = document.createElement('span');
      text.textContent = alias;
      chip.appendChild(text);

      var rm = document.createElement('button');
      rm.type = 'button';
      rm.setAttribute('aria-label', 'Remove alias ' + alias);
      rm.textContent = '\u00d7';
      rm.addEventListener('click', function () {
        state.aliases.splice(idx, 1);
        markDirty(true);
        renderAliases();
        updateLiveHints();
      });
      chip.appendChild(rm);

      el.aliasesChips.appendChild(chip);
    });
  }

  // Steps Editor
  function renderSteps() {
    el.stepsList.textContent = '';
    var nonEmptyCount = state.steps.filter(function (s) {
      return s.trim() !== '';
    }).length;
    el.stepsCount.textContent = nonEmptyCount + (nonEmptyCount === 1 ? ' step' : ' steps');

    state.steps.forEach(function (stepText, idx) {
      var row = document.createElement('div');
      row.className = 'step-row';

      var num = document.createElement('div');
      num.className = 'step-num';
      num.textContent = String(idx + 1);
      row.appendChild(num);

      var ta = document.createElement('textarea');
      ta.rows = 2;
      ta.placeholder = 'Describe step ' + (idx + 1) + '...';
      ta.value = stepText;
      ta.addEventListener('input', function () {
        state.steps[idx] = ta.value;
        markDirty(true);
        var count = state.steps.filter(function (s) {
          return s.trim() !== '';
        }).length;
        el.stepsCount.textContent = count + (count === 1 ? ' step' : ' steps');
      });
      row.appendChild(ta);

      var controls = document.createElement('div');
      controls.className = 'step-controls';

      var upBtn = document.createElement('button');
      upBtn.type = 'button';
      upBtn.title = 'Move up';
      upBtn.setAttribute('aria-label', 'Move step ' + (idx + 1) + ' up');
      upBtn.textContent = '\u2191';
      upBtn.disabled = idx === 0;
      upBtn.addEventListener('click', function () {
        if (idx === 0) return;
        var tmp = state.steps[idx - 1];
        state.steps[idx - 1] = state.steps[idx];
        state.steps[idx] = tmp;
        markDirty(true);
        renderSteps();
      });
      controls.appendChild(upBtn);

      var downBtn = document.createElement('button');
      downBtn.type = 'button';
      downBtn.title = 'Move down';
      downBtn.setAttribute('aria-label', 'Move step ' + (idx + 1) + ' down');
      downBtn.textContent = '\u2193';
      downBtn.disabled = idx === state.steps.length - 1;
      downBtn.addEventListener('click', function () {
        if (idx >= state.steps.length - 1) return;
        var tmp = state.steps[idx + 1];
        state.steps[idx + 1] = state.steps[idx];
        state.steps[idx] = tmp;
        markDirty(true);
        renderSteps();
      });
      controls.appendChild(downBtn);

      var rmBtn = document.createElement('button');
      rmBtn.type = 'button';
      rmBtn.className = 'step-remove';
      rmBtn.title = 'Remove step';
      rmBtn.setAttribute('aria-label', 'Remove step ' + (idx + 1));
      rmBtn.textContent = '\u00d7';
      rmBtn.addEventListener('click', function () {
        state.steps.splice(idx, 1);
        markDirty(true);
        renderSteps();
      });
      controls.appendChild(rmBtn);

      row.appendChild(controls);
      el.stepsList.appendChild(row);
    });
  }

  // Paste JSON Quick-Fill
  function setJsonStatus(msg, statusType) {
    if (!msg) {
      el.jsonStatus.classList.add('hidden');
      el.jsonStatus.textContent = '';
      el.jsonStatus.removeAttribute('data-state');
      return;
    }
    el.jsonStatus.textContent = msg;
    el.jsonStatus.setAttribute('data-state', statusType || 'success');
    el.jsonStatus.classList.remove('hidden');
  }

  function applyPastedJson() {
    var raw = el.jsonInput.value.trim();
    if (!raw) {
      setJsonStatus('Paste a JSON object first.', 'error');
      return;
    }
    // Strip optional markdown ```json fences
    raw = raw.replace(/^```(?:json)?\s*/i, '').replace(/\s*```$/, '').trim();

    var parsed;
    try {
      parsed = JSON.parse(raw);
    } catch (e) {
      setJsonStatus('Invalid JSON: ' + e.message, 'error');
      return;
    }

    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      setJsonStatus('Expected a single JSON object (not an array).', 'error');
      return;
    }

    var warnings = [];

    if (typeof parsed.name === 'string') {
      el.fieldName.value = parsed.name.trim();
    }

    if (state.mode === 'create') {
      if (typeof parsed.id === 'string' && parsed.id.trim()) {
        el.fieldId.value = parsed.id.trim().toLowerCase();
        state.slugAuto = false;
        el.btnResetSlug.classList.remove('hidden');
      } else if (el.fieldName.value.trim()) {
        el.fieldId.value = slugify(el.fieldName.value);
        state.slugAuto = true;
        el.btnResetSlug.classList.add('hidden');
      }
    }

    if (typeof parsed.equipment === 'string' && parsed.equipment.trim()) {
      var eq = parsed.equipment.trim().toLowerCase();
      if (EQUIPMENT_LABELS[eq]) {
        el.fieldEquipment.value = eq;
      } else {
        warnings.push('Unknown equipment "' + parsed.equipment + '"');
      }
    }

    if (typeof parsed.primary_muscle === 'string' && parsed.primary_muscle.trim()) {
      var pm = parsed.primary_muscle.trim().toLowerCase();
      if (MUSCLE_LABELS[pm]) {
        el.fieldPrimaryMuscle.value = pm;
      } else {
        warnings.push('Unknown primary_muscle "' + parsed.primary_muscle + '"');
      }
    }

    if (Array.isArray(parsed.secondary_muscles)) {
      var nextSec = new Set();
      parsed.secondary_muscles.forEach(function (m) {
        var norm = String(m || '').trim().toLowerCase();
        if (!norm) return;
        if (MUSCLE_LABELS[norm]) {
          if (norm !== el.fieldPrimaryMuscle.value) {
            nextSec.add(norm);
          }
        } else {
          warnings.push('Unknown secondary muscle "' + m + '"');
        }
      });
      state.secondaryMuscles = nextSec;
    }

    if (Array.isArray(parsed.aliases)) {
      var seen = {};
      var nextAliases = [];
      parsed.aliases.forEach(function (a) {
        var norm = String(a || '').trim().toLowerCase();
        if (norm && !seen[norm]) {
          seen[norm] = true;
          nextAliases.push(norm);
        }
      });
      state.aliases = nextAliases;
    }

    if (Array.isArray(parsed.steps)) {
      var nextSteps = parsed.steps
        .map(function (s) {
          return String(s || '').trim();
        })
        .filter(Boolean);
      state.steps = nextSteps.length > 0 ? nextSteps : [''];
    }

    syncSecondaryMuscleChips();
    renderAliases();
    renderSteps();
    markDirty(true);
    updateLiveHints();

    if (warnings.length > 0) {
      setJsonStatus('Form filled with warnings: ' + warnings.join('; ') + '.', 'warn');
    } else {
      setJsonStatus('Form filled from JSON. Review and click Save.', 'success');
    }
  }

  // Form Submission
  function handleFormSubmit(event) {
    event.preventDefault();
    if (state.saving) return;
    clearFormErrorBanner();

    // Commit any pending text sitting in alias input
    if (el.aliasInput.value.trim()) {
      addAliasesFromText(el.aliasInput.value);
      el.aliasInput.value = '';
    }

    var name = el.fieldName.value.trim();
    var id = el.fieldId.value.trim();
    var equipment = el.fieldEquipment.value;
    var primaryMuscle = el.fieldPrimaryMuscle.value;
    var secondaryMuscles = Array.from(state.secondaryMuscles).filter(function (m) {
      return m !== primaryMuscle;
    });
    var steps = state.steps
      .map(function (s) {
        return s.trim();
      })
      .filter(Boolean);
    var aliases = state.aliases.slice();

    var localErrors = [];
    if (!name || name.length < 2) {
      localErrors.push({ field: 'name', problem: 'Name must be at least 2 characters.' });
    }
    if (state.mode === 'create') {
      if (!id) {
        localErrors.push({ field: 'id', problem: 'ID slug is required.' });
      } else if (!SLUG_RE.test(id)) {
        localErrors.push({
          field: 'id',
          problem: 'ID must be lowercase kebab-case (e.g. cable-face-pull).',
        });
      }
    }
    if (!equipment) {
      localErrors.push({ field: 'equipment', problem: 'Select an equipment type.' });
    }
    if (!primaryMuscle) {
      localErrors.push({ field: 'primary_muscle', problem: 'Select a primary muscle.' });
    }

    if (localErrors.length > 0) {
      showFormErrorBanner('Please fix the highlighted fields before saving.', localErrors);
      return;
    }

    var isCreate = state.mode === 'create';
    var payload = {
      name: name,
      equipment: equipment,
      primary_muscle: primaryMuscle,
      secondary_muscles: secondaryMuscles,
      steps: steps,
      aliases: aliases,
    };
    if (isCreate) {
      payload.id = id;
    }

    var method = isCreate ? 'POST' : 'PUT';
    var path = isCreate
      ? '/admin/exercises'
      : '/admin/exercises/' + encodeURIComponent(state.selectedId);

    state.saving = true;
    el.btnSave.disabled = true;
    el.btnSave.textContent = isCreate ? 'Creating...' : 'Saving...';

    apiRequest(method, path, payload)
      .then(function (savedRaw) {
        var saved = normalizeExercise(
          savedRaw || Object.assign({ id: isCreate ? id : state.selectedId }, payload)
        );
        var idx = state.exercises.findIndex(function (ex) {
          return ex.id === saved.id;
        });
        if (idx >= 0) {
          state.exercises[idx] = saved;
        } else {
          state.exercises.push(saved);
        }
        sortExercises(state.exercises);
        enterEditMode(saved);
        showToast(
          isCreate ? 'Created "' + saved.name + '"' : 'Saved changes to "' + saved.name + '"',
          'success'
        );
      })
      .catch(function (err) {
        if (err && err.status === 401) {
          lockSession('Session expired or password rejected. Please unlock again.');
          return;
        }
        showFormErrorBanner(
          (err && err.message) || 'Failed to save exercise.',
          err && err.fields ? err.fields : []
        );
      })
      .finally(function () {
        state.saving = false;
        el.btnSave.disabled = false;
        el.btnSave.textContent = state.mode === 'create' ? 'Create Exercise' : 'Save Changes';
      });
  }

  // Event Wiring
  function bindEvents() {
    el.togglePwBtn.addEventListener('click', function () {
      var showing = el.adminPassword.type === 'text';
      el.adminPassword.type = showing ? 'password' : 'text';
      el.pwEyeOpen.classList.toggle('hidden', !showing);
      el.pwEyeClosed.classList.toggle('hidden', showing);
      el.togglePwBtn.setAttribute('aria-label', showing ? 'Show password' : 'Hide password');
    });

    el.unlockForm.addEventListener('submit', function (event) {
      event.preventDefault();
      var pw = el.adminPassword.value;
      if (!pw) {
        showUnlockError('Enter the admin password.');
        el.adminPassword.focus();
        return;
      }
      unlockWithPassword(pw, false);
    });

    el.btnRefresh.addEventListener('click', refreshCatalog);
    el.btnLock.addEventListener('click', function () {
      if (!confirmDiscardIfDirty()) return;
      lockSession('');
    });

    el.btnNewExercise.addEventListener('click', function () {
      enterCreateMode(false);
      el.fieldName.focus();
    });

    el.searchInput.addEventListener('input', renderExerciseList);
    el.filterMuscle.addEventListener('change', renderExerciseList);
    el.filterEquipment.addEventListener('change', renderExerciseList);
    el.btnClearFilters.addEventListener('click', function () {
      el.searchInput.value = '';
      el.filterMuscle.value = '';
      el.filterEquipment.value = '';
      renderExerciseList();
    });

    el.btnToggleJson.addEventListener('click', function () {
      var isHidden = el.jsonDrawer.classList.toggle('hidden');
      el.btnToggleJson.setAttribute('aria-expanded', isHidden ? 'false' : 'true');
      setJsonStatus('', null);
      if (!isHidden) el.jsonInput.focus();
    });

    el.btnCloseJson.addEventListener('click', function () {
      el.jsonDrawer.classList.add('hidden');
      el.btnToggleJson.setAttribute('aria-expanded', 'false');
      setJsonStatus('', null);
    });

    el.btnApplyJson.addEventListener('click', applyPastedJson);

    el.fieldName.addEventListener('input', function () {
      markDirty(true);
      if (state.mode === 'create' && state.slugAuto) {
        el.fieldId.value = slugify(el.fieldName.value);
      }
      updateLiveHints();
    });

    el.fieldId.addEventListener('input', function () {
      if (state.mode !== 'create') return;
      markDirty(true);
      state.slugAuto = false;
      el.btnResetSlug.classList.remove('hidden');
      updateLiveHints();
    });

    el.btnResetSlug.addEventListener('click', function () {
      if (state.mode !== 'create') return;
      state.slugAuto = true;
      el.fieldId.value = slugify(el.fieldName.value);
      el.btnResetSlug.classList.add('hidden');
      updateLiveHints();
    });

    el.fieldEquipment.addEventListener('change', function () {
      markDirty(true);
    });

    el.fieldPrimaryMuscle.addEventListener('change', function () {
      markDirty(true);
      syncSecondaryMuscleChips();
    });

    el.aliasInput.addEventListener('keydown', function (event) {
      if (event.key === 'Enter' || event.key === ',') {
        event.preventDefault();
        if (el.aliasInput.value.trim()) {
          addAliasesFromText(el.aliasInput.value);
          el.aliasInput.value = '';
        }
      }
    });

    el.btnAddAlias.addEventListener('click', function () {
      if (el.aliasInput.value.trim()) {
        addAliasesFromText(el.aliasInput.value);
        el.aliasInput.value = '';
      }
      el.aliasInput.focus();
    });

    el.btnAddStep.addEventListener('click', function () {
      state.steps.push('');
      markDirty(true);
      renderSteps();
      var inputs = el.stepsList.querySelectorAll('textarea');
      if (inputs.length > 0) inputs[inputs.length - 1].focus();
    });

    el.btnReset.addEventListener('click', function () {
      if (state.mode === 'edit' && state.selectedId) {
        var existing = state.exercises.find(function (ex) {
          return ex.id === state.selectedId;
        });
        if (existing) {
          enterEditMode(existing);
          return;
        }
      }
      enterCreateMode(true);
    });

    el.exerciseForm.addEventListener('submit', handleFormSubmit);
  }

  // Bootstrap
  function init() {
    initTheme();
    initEnvironmentBadge();
    populateMuscleSelect(el.filterMuscle, 'All muscles');
    populateEquipmentSelect(el.filterEquipment, 'All equipment');
    populateEquipmentSelect(el.fieldEquipment, 'Select equipment...');
    populateMuscleSelect(el.fieldPrimaryMuscle, 'Select primary muscle...');
    buildSecondaryMusclesGrid();
    bindEvents();

    // Auto-restore session if password is already stored in this tab
    var savedPw = '';
    try {
      savedPw = sessionStorage.getItem(SESSION_PW_KEY) || '';
    } catch (e) {}
    if (savedPw) {
      unlockWithPassword(savedPw, true);
    } else {
      el.adminPassword.focus();
    }
  }

  init();
})();
