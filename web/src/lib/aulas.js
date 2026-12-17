export const CAMPUS_TZ = 'America/Monterrey';

export const DAY_NAMES = {
  1: 'Lunes',
  2: 'Martes',
  3: 'Miércoles',
  4: 'Jueves',
  5: 'Viernes',
  6: 'Sábado',
  7: 'Domingo'
};

export const DAY_SHORT = {
  1: 'Lun',
  2: 'Mar',
  3: 'Mié',
  4: 'Jue',
  5: 'Vie',
  6: 'Sáb',
  7: 'Dom'
};

const roomCollator = new Intl.Collator('es-MX', { numeric: true, sensitivity: 'base' });

export function sortRooms(rooms) {
  return [...rooms].sort((a, b) => roomCollator.compare(a, b));
}

export function formatMinutes(total) {
  const t = ((Number(total) % 1440) + 1440) % 1440;
  const h = Math.floor(t / 60);
  const m = t % 60;
  return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}`;
}

export function formatTimeRange(start, end) {
  return `${formatMinutes(start)}–${formatMinutes(end)}`;
}

// Devuelve día ISO (1 = lunes ... 7 = domingo) y minutos del día en la zona
// horaria de Monterrey, sin importar la zona configurada en el dispositivo.
export function nowInMonterrey(date = new Date()) {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: CAMPUS_TZ,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    weekday: 'short',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23'
  }).formatToParts(date);
  const map = {};
  for (const p of parts) map[p.type] = p.value;
  const weekdayMap = { Mon: 1, Tue: 2, Wed: 3, Thu: 4, Fri: 5, Sat: 6, Sun: 7 };
  const hour = Number(map.hour) % 24;
  const minute = Number(map.minute);
  return {
    day: weekdayMap[map.weekday] || 1,
    minutes: hour * 60 + minute,
    label: `${String(hour).padStart(2, '0')}:${String(minute).padStart(2, '0')}`,
    dateLabel: `${map.day}/${map.month}/${map.year}`
  };
}

export function formatImportDate(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat('es-MX', {
    timeZone: CAMPUS_TZ,
    dateStyle: 'medium',
    timeStyle: 'short'
  }).format(d);
}

export function blockStarts(data) {
  if (!data || !data.disponible) return [];
  const out = [];
  for (let t = data.inicio_min; t + 60 <= data.fin_min; t += 60) out.push(t);
  return out;
}

export function endOptions(data, start) {
  if (!data || !data.disponible) return [];
  const out = [];
  for (let t = start + 60; t <= data.fin_min; t += 60) out.push(t);
  if (out.length === 0) out.push(data.fin_min);
  return out;
}

function clampBlock(data, minutes) {
  const floored = Math.floor(minutes / 60) * 60;
  return Math.min(Math.max(floored, data.inicio_min), data.fin_min - 60);
}

// Selecciona día y bloque iniciales: "ahora" si hay clases en curso; si no,
// el siguiente día con clases (u hoy más tarde) con aviso de ajuste.
export function resolveInitialSelection(data, now) {
  if (!data || !data.disponible || !data.dias || data.dias.length === 0) return null;
  const days = [...data.dias].sort((a, b) => a - b);
  const todayHas = days.includes(now.day);
  if (todayHas && now.minutes >= data.inicio_min && now.minutes < data.fin_min) {
    const start = clampBlock(data, now.minutes);
    return {
      day: now.day,
      start,
      end: Math.min(start + 60, data.fin_min),
      adjusted: false,
      reason: ''
    };
  }
  if (todayHas && now.minutes < data.inicio_min) {
    return {
      day: now.day,
      start: data.inicio_min,
      end: Math.min(data.inicio_min + 60, data.fin_min),
      adjusted: true,
      reason: 'before_first_class'
    };
  }
  const nextDay = days.find((d) => d > now.day);
  const day = nextDay ?? days[0];
  return {
    day,
    start: data.inicio_min,
    end: Math.min(data.inicio_min + 60, data.fin_min),
    adjusted: true,
    reason: nextDay === undefined ? 'next_week' : todayHas ? 'after_last_class' : 'next_class_day'
  };
}

export function overlaps(session, day, start, end) {
  return session.dia === day && session.inicio_min < end && session.fin_min > start;
}

export function roomSessionsInRange(sessions, room, day, start, end) {
  return sessions
    .filter((s) => s.aula === room && overlaps(s, day, start, end))
    .sort((a, b) => a.inicio_min - b.inicio_min || a.materia.localeCompare(b.materia, 'es'));
}

export function roomSessionsForDay(sessions, room, day) {
  return sessions
    .filter((s) => s.aula === room && s.dia === day)
    .sort((a, b) => a.inicio_min - b.inicio_min || a.materia.localeCompare(b.materia, 'es'));
}

export function roomIsFree(sessions, room, day, start, end) {
  return !sessions.some((s) => s.aula === room && overlaps(s, day, start, end));
}
