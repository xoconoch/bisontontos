<script>
  import {
    buscarEjercicios, obtenerEjercicio, crearEjercicios, eliminarEjercicio,
    subirFigura, listarRelaciones, agregarRelacion, eliminarRelacion,
    agregarFigura, eliminarFigura
  } from '$lib/api/admin/ejercicios.js';
  import { confirmSheet } from '$lib/ui.svelte.js';
  import { ok, fail, camposDe } from '$lib/admin/feedback.svelte.js';

  const emptyPedagogico = () => ({
    dominio: '', tema: '', subtema: '', nivel: 'introductorio', tipo: 'cálculo',
    competencias: '', prerequisitos: '', palabras_clave: '', sinonimos: '', etiquetas: ''
  });
  const emptyForm = () => ({
    id_externo: '', typst: '', katex: '', resumen: '',
    identificacion: { numeros_ejercicio: '', seccion: '', capitulo: '', tipo_ejercicio: 'regular' },
    figuras: [],
    pedagogico: emptyPedagogico(),
    metadatos: {
      autores: '', titulo: '', edicion: '', editorial: '', anio: '',
      ubicacion: '', url: '', licencia: '', url_licencia: '',
      idioma_original: 'es', atribucion: 'Traducción propia'
    }
  });

  let form = $state(emptyForm());
  let errores = $state({});
  let creando = $state(false);
  let subiendoFigura = $state(false);
  let creadoId = $state('');

  let consulta = $state('');
  let resultados = $state([]);
  let buscando = $state(false);
  let seleccionado = $state(null);
  let relaciones = $state([]);
  let detalleBusy = $state(false);
  let destinoConsulta = $state('');
  let destinos = $state([]);
  let destinoBusy = $state(false);
  let relacionForm = $state({ destino_id: '', etiqueta: '', texto: '', ocurrencia: 1 });
  let relacionBusy = $state(false);
  let figuraForm = $state({ id: '', alt: '', leyenda: '' });
  let figuraArchivo = $state(null);
  let figuraBusy = $state(false);
  let figuraInput = $state(null);

  function splitList(raw) {
    return String(raw || '').split(/[\n,]+/).map((x) => x.trim()).filter(Boolean);
  }

  function nextLocalFigureID(existing) {
    const ids = new Set((existing || []).map((f) => String(f.id || '')));
    let i = 1;
    while (ids.has(`fig-${i}`)) i++;
    return `fig-${i}`;
  }

  async function subirArchivoFigura(file) {
    return await subirFigura(file);
  }

  async function onFormFigures(event) {
    const files = [...(event.currentTarget.files || [])];
    if (!files.length) return;
    subiendoFigura = true;
    try {
      for (const file of files) {
        if ((form.figuras || []).length >= 8) { fail(new Error('Máximo 8 figuras por ejercicio')); break; }
        const res = await subirArchivoFigura(file);
        const id = nextLocalFigureID(form.figuras);
        form = {
          ...form,
          figuras: [...(form.figuras || []), {
            id, figura_id: res.id, url: res.url,
            alt: file.name.replace(/\.[^.]+$/, ''), leyenda: ''
          }]
        };
      }
    } catch (e) { fail(e); } finally { subiendoFigura = false; event.currentTarget.value = ''; }
  }

  function quitarFormFigure(id) {
    form = { ...form, figuras: (form.figuras || []).filter((f) => f.id !== id) };
  }

  async function crearEjercicio() {
    const f = form;
    const p = f.pedagogico;
    const m = f.metadatos;
    const i = f.identificacion;
    errores = {};
    const listas = {
      competencias: splitList(p.competencias),
      prerequisitos: splitList(p.prerequisitos),
      palabras_clave: splitList(p.palabras_clave),
      sinonimos: splitList(p.sinonimos)
    };
    const etiquetas = splitList(p.etiquetas);
    const obligatorios = {
      typst: f.typst, katex: f.katex, resumen: f.resumen,
      numeros_ejercicio: i.numeros_ejercicio, seccion: i.seccion,
      capitulo: i.capitulo, tipo_ejercicio: i.tipo_ejercicio,
      dominio: p.dominio, tema: p.tema, subtema: p.subtema,
      autores: m.autores, titulo: m.titulo, edicion: m.edicion, editorial: m.editorial,
      ubicacion: m.ubicacion, url: m.url, licencia: m.licencia,
      url_licencia: m.url_licencia, idioma_original: m.idioma_original, atribucion: m.atribucion
    };
    const faltante = Object.entries(obligatorios).find(([, v]) => !String(v || '').trim());
    if (faltante) { fail(new Error(`Falta el campo obligatorio: ${faltante[0]}`)); return; }
    if (!Number.isFinite(Number(m.anio)) || Number(m.anio) <= 0) { fail(new Error('El año debe ser un número válido')); return; }
    for (const [key, list] of Object.entries(listas)) {
      if (!list.length) { fail(new Error(`Agrega al menos un elemento en ${key}`)); return; }
    }
    const payload = {
      id_externo: f.id_externo.trim(),
      typst: f.typst,
      katex: f.katex,
      resumen: f.resumen,
      identificacion: {
        numeros_ejercicio: splitList(i.numeros_ejercicio),
        seccion: i.seccion.trim(),
        capitulo: i.capitulo.trim(),
        tipo_ejercicio: i.tipo_ejercicio
      },
      figuras: (f.figuras || []).map((fig) => ({
        id: String(fig.id || '').trim(),
        figura_id: fig.figura_id || undefined,
        url: fig.url || undefined,
        alt: String(fig.alt || '').trim(),
        leyenda: String(fig.leyenda || '').trim() || undefined
      })),
      pedagogico: {
        dominio: p.dominio.trim(), tema: p.tema.trim(), subtema: p.subtema.trim(),
        nivel: p.nivel, tipo: p.tipo, ...listas,
        ...(etiquetas.length ? { etiquetas } : {})
      },
      metadatos: {
        autores: m.autores.trim(), titulo: m.titulo.trim(), edicion: m.edicion.trim(),
        editorial: m.editorial.trim(), anio: Number(m.anio), ubicacion: m.ubicacion.trim(),
        url: m.url.trim(), licencia: m.licencia.trim(), url_licencia: m.url_licencia.trim(),
        idioma_original: m.idioma_original.trim(), atribucion: m.atribucion.trim()
      }
    };
    creando = true;
    try {
      const res = await crearEjercicios([payload]);
      creadoId = res.elementos?.[0]?.id || '';
      ok(`Ejercicio guardado (${creadoId}). El worker lo embebirá en segundo plano.`);
      form = emptyForm();
      if (consulta.trim()) await buscar();
    } catch (e) {
      errores = camposDe(e);
      fail(e);
    } finally { creando = false; }
  }

  async function buscar() {
    buscando = true;
    try {
      const res = await buscarEjercicios({ buscar: consulta.trim(), limite: 10 });
      resultados = res.elementos || [];
    } catch (e) { fail(e); resultados = []; } finally { buscando = false; }
  }

  async function seleccionar(id) {
    detalleBusy = true;
    try {
      const [ex, rel] = await Promise.all([obtenerEjercicio(id), listarRelaciones(id)]);
      seleccionado = ex;
      relaciones = rel.elementos || [];
      destinoConsulta = '';
      destinos = [];
      relacionForm = { destino_id: '', etiqueta: '', texto: '', ocurrencia: 1 };
      figuraForm = { id: '', alt: '', leyenda: '' };
      figuraArchivo = null;
      if (figuraInput) figuraInput.value = '';
    } catch (e) { fail(e); } finally { detalleBusy = false; }
  }

  async function refrescarSeleccionado() {
    if (seleccionado) await seleccionar(seleccionado.id);
  }

  async function buscarDestinos() {
    if (!destinoConsulta.trim()) { destinos = []; return; }
    destinoBusy = true;
    try {
      const res = await buscarEjercicios({ buscar: destinoConsulta.trim(), limite: 8 });
      destinos = res.elementos || [];
    } catch (e) { fail(e); } finally { destinoBusy = false; }
  }

  function elegirDestino(ex) {
    const ref = [ex.metadatos?.titulo, ex.metadatos?.ubicacion].filter(Boolean).join(' · ');
    relacionForm = { ...relacionForm, destino_id: ex.id, etiqueta: `${ref || ex.id} (${ex.id})` };
    destinos = [];
  }

  async function agregarRelacionManual() {
    if (!relacionForm.destino_id) { fail(new Error('Selecciona un ejercicio destino')); return; }
    relacionBusy = true;
    try {
      await agregarRelacion(seleccionado.id, {
        destino_id: relacionForm.destino_id,
        texto: relacionForm.texto,
        ocurrencia: Number(relacionForm.ocurrencia) || 1
      });
      ok('Relación manual agregada');
      relacionForm = { destino_id: '', etiqueta: '', texto: '', ocurrencia: 1 };
      await refrescarSeleccionado();
    } catch (e) { fail(e); } finally { relacionBusy = false; }
  }

  async function borrarRelacion(relId) {
    try {
      await eliminarRelacion(seleccionado.id, relId);
      ok('Relación eliminada');
      await refrescarSeleccionado();
    } catch (e) { fail(e); }
  }

  async function agregarFiguraEjercicio() {
    if (!figuraArchivo) { fail(new Error('Selecciona una imagen')); return; }
    figuraBusy = true;
    try {
      const subida = await subirArchivoFigura(figuraArchivo);
      const localID = figuraForm.id.trim() || nextLocalFigureID(seleccionado.figuras || []);
      const alt = figuraForm.alt.trim() || figuraArchivo.name.replace(/\.[^.]+$/, '');
      const res = await agregarFigura(seleccionado.id, {
        id: localID, figura_id: subida.id, url: subida.url, alt,
        leyenda: figuraForm.leyenda.trim() || undefined
      });
      seleccionado = res;
      figuraForm = { id: '', alt: '', leyenda: '' };
      figuraArchivo = null;
      if (figuraInput) figuraInput.value = '';
      ok('Figura agregada al ejercicio');
    } catch (e) { fail(e); } finally { figuraBusy = false; }
  }

  async function quitarFiguraEjercicio(localID) {
    try {
      seleccionado = await eliminarFigura(seleccionado.id, localID);
      ok('Figura quitada del ejercicio');
    } catch (e) { fail(e); }
  }

  async function borrarEjercicio() {
    const sure = await confirmSheet({
      title: '¿Eliminar ejercicio?',
      message: `Se eliminará el ejercicio ${seleccionado.id} junto con sus relaciones y vectores.`,
      confirmLabel: 'Eliminar', danger: true
    });
    if (!sure) return;
    try {
      await eliminarEjercicio(seleccionado.id);
      ok('Ejercicio eliminado');
      seleccionado = null;
      relaciones = [];
      if (consulta.trim()) await buscar();
    } catch (e) { fail(e); }
  }
</script>

<div class="admin-card">
  <h2>Crear ejercicio manualmente</h2>
  <p class="admin-muted">Se aplica la validación estricta: todos los campos marcados son obligatorios.</p>
  <div class="admin-grid-two">
    <label class="admin-field">ID externo (opcional)<input bind:value={form.id_externo} /></label>
    <label class="admin-field">Tipo de ejercicio
      <select bind:value={form.identificacion.tipo_ejercicio}>
        <option value="regular">regular</option>
        <option value="adicional">adicional</option>
        <option value="repaso">repaso</option>
      </select>
    </label>
    <label class="admin-field">Números (separados por coma)<input bind:value={form.identificacion.numeros_ejercicio} /></label>
    <label class="admin-field">Sección<input bind:value={form.identificacion.seccion} /></label>
    <label class="admin-field">Capítulo<input bind:value={form.identificacion.capitulo} /></label>
  </div>
  <label class="admin-field" style="margin-top: 10px;">Resumen<input bind:value={form.resumen} /></label>
  <label class="admin-field" style="margin-top: 10px;">Typst<textarea bind:value={form.typst}></textarea></label>
  <label class="admin-field" style="margin-top: 10px;">KaTeX<textarea bind:value={form.katex}></textarea></label>

  <h3>Pedagógico</h3>
  <div class="admin-grid-two">
    <label class="admin-field">Dominio<input bind:value={form.pedagogico.dominio} /></label>
    <label class="admin-field">Tema<input bind:value={form.pedagogico.tema} /></label>
    <label class="admin-field">Subtema<input bind:value={form.pedagogico.subtema} /></label>
    <label class="admin-field">Nivel
      <select bind:value={form.pedagogico.nivel}>
        <option value="introductorio">introductorio</option>
        <option value="intermedio">intermedio</option>
        <option value="avanzado">avanzado</option>
      </select>
    </label>
    <label class="admin-field">Tipo
      <select bind:value={form.pedagogico.tipo}>
        <option value="cálculo">cálculo</option>
        <option value="demostración">demostración</option>
        <option value="problema verbal">problema verbal</option>
        <option value="conceptual">conceptual</option>
      </select>
    </label>
    <label class="admin-field">Competencias (coma)<input bind:value={form.pedagogico.competencias} /></label>
    <label class="admin-field">Prerrequisitos (coma)<input bind:value={form.pedagogico.prerequisitos} /></label>
    <label class="admin-field">Palabras clave (coma)<input bind:value={form.pedagogico.palabras_clave} /></label>
    <label class="admin-field">Sinónimos (coma)<input bind:value={form.pedagogico.sinonimos} /></label>
    <label class="admin-field">Etiquetas (coma)<input bind:value={form.pedagogico.etiquetas} placeholder="Usar calculadora" /></label>
  </div>

  <h3>Metadatos</h3>
  <div class="admin-grid-two">
    <label class="admin-field">Autores<input bind:value={form.metadatos.autores} /></label>
    <label class="admin-field">Título<input bind:value={form.metadatos.titulo} /></label>
    <label class="admin-field">Edición<input bind:value={form.metadatos.edicion} /></label>
    <label class="admin-field">Editorial<input bind:value={form.metadatos.editorial} /></label>
    <label class="admin-field">Año<input type="number" bind:value={form.metadatos.anio} /></label>
    <label class="admin-field">Ubicación<input bind:value={form.metadatos.ubicacion} /></label>
    <label class="admin-field">URL<input bind:value={form.metadatos.url} /></label>
    <label class="admin-field">Licencia<input bind:value={form.metadatos.licencia} /></label>
    <label class="admin-field">URL de licencia<input bind:value={form.metadatos.url_licencia} /></label>
    <label class="admin-field">Idioma original<input bind:value={form.metadatos.idioma_original} /></label>
    <label class="admin-field">Atribución<input bind:value={form.metadatos.atribucion} /></label>
  </div>

  <h3>Figuras</h3>
  <input type="file" accept="image/jpeg,image/png,image/webp" multiple onchange={onFormFigures} disabled={subiendoFigura} />
  {#if subiendoFigura}<span class="admin-muted">Subiendo figuras…</span>{/if}
  {#if form.figuras?.length}
    <div class="admin-list" style="margin-top: 8px;">
      {#each form.figuras as fig (fig.id)}
        <div class="admin-item admin-actions" style="align-items: center; justify-content: space-between;">
          <span><strong>{fig.id}</strong> · {fig.alt}</span>
          <button class="admin-btn secondary small" type="button" onclick={() => quitarFormFigure(fig.id)}>Quitar</button>
        </div>
      {/each}
    </div>
  {/if}
  {#if Object.keys(errores).length}
    <ul class="admin-error">{#each Object.entries(errores) as [k, v]}<li>{k}: {v}</li>{/each}</ul>
  {/if}
  <div class="admin-actions" style="margin-top: 12px;">
    <button class="admin-btn" type="button" disabled={creando} onclick={crearEjercicio}>{creando ? 'Guardando…' : 'Guardar ejercicio'}</button>
  </div>
  {#if creadoId}<p class="admin-success">Creado: {creadoId}</p>{/if}
</div>

<div class="admin-card">
  <h2>Administrar ejercicios existentes</h2>
  <form class="admin-row" onsubmit={(e) => { e.preventDefault(); buscar(); }}>
    <label class="admin-field" style="flex: 1;">Buscar
      <input bind:value={consulta} placeholder="Texto o filtros" />
    </label>
    <button class="admin-btn" type="submit" disabled={buscando}>{buscando ? 'Buscando…' : 'Buscar'}</button>
  </form>
  {#if resultados.length}
    <div class="admin-list" style="margin-top: 10px;">
      {#each resultados as ex (ex.id)}
        <div class="admin-item admin-actions" style="justify-content: space-between; align-items: center;">
          <span><strong>{ex.metadatos?.titulo || 'Sin título'}</strong> · {ex.id}</span>
          <button class="admin-btn secondary small" type="button" onclick={() => seleccionar(ex.id)}>Seleccionar</button>
        </div>
      {/each}
    </div>
  {/if}

  {#if detalleBusy}
    <p class="admin-muted">Cargando detalle…</p>
  {:else if seleccionado}
    <div class="admin-item" style="margin-top: 12px;">
      <div class="admin-actions" style="justify-content: space-between; align-items: center;">
        <h3 style="margin: 0;">Seleccionado: {seleccionado.metadatos?.titulo || seleccionado.id}</h3>
        <button class="admin-btn danger small" type="button" onclick={borrarEjercicio}>Eliminar ejercicio</button>
      </div>
      <p class="admin-muted">{seleccionado.id} · {seleccionado.metadatos?.autores} · {seleccionado.metadatos?.anio}</p>

      <h3>Relaciones manuales</h3>
      {#if relaciones.length}
        <div class="admin-list">
          {#each relaciones as rel (rel.id)}
            <div class="admin-item admin-actions" style="justify-content: space-between; align-items: center;">
              <span>#{rel.id} · {rel.origen} · {rel.texto || 'sin texto'} → {rel.destino_id || 'sin resolver'}</span>
              {#if rel.origen === 'manual'}
                <button class="admin-btn secondary small" type="button" onclick={() => borrarRelacion(rel.id)}>Eliminar</button>
              {/if}
            </div>
          {/each}
        </div>
      {:else}
        <p class="admin-muted">Sin relaciones.</p>
      {/if}
      <div class="admin-row" style="margin-top: 10px;">
        <label class="admin-field">Buscar destino
          <input bind:value={destinoConsulta} oninput={buscarDestinos} placeholder="Título o texto" />
        </label>
        <label class="admin-field" style="flex: 1;">Destino
          <input bind:value={relacionForm.etiqueta} readonly placeholder="Elige un resultado" />
        </label>
        <label class="admin-field">Texto ancla (opcional)<input bind:value={relacionForm.texto} /></label>
        <label class="admin-field">Ocurrencia<input type="number" min="1" bind:value={relacionForm.ocurrencia} /></label>
        <button class="admin-btn small" type="button" disabled={relacionBusy} onclick={agregarRelacionManual}>Agregar relación</button>
      </div>
      {#if destinoBusy}<p class="admin-muted">Buscando destinos…</p>{/if}
      {#if destinos.length}
        <div class="admin-list">
          {#each destinos as d (d.id)}
            <button class="admin-btn secondary small" type="button" onclick={() => elegirDestino(d)}>
              {d.metadatos?.titulo || d.id} — {d.id}
            </button>
          {/each}
        </div>
      {/if}

      <h3>Figuras del ejercicio</h3>
      {#if seleccionado.figuras?.length}
        <div class="admin-list">
          {#each seleccionado.figuras as fig (fig.id)}
            <div class="admin-item admin-actions" style="justify-content: space-between; align-items: center;">
              <span><strong>{fig.id}</strong> · {fig.alt}</span>
              <button class="admin-btn secondary small" type="button" onclick={() => quitarFiguraEjercicio(fig.id)}>Quitar</button>
            </div>
          {/each}
        </div>
      {:else}
        <p class="admin-muted">Sin figuras.</p>
      {/if}
      <div class="admin-row" style="margin-top: 10px;">
        <label class="admin-field">Archivo<input type="file" accept="image/jpeg,image/png,image/webp" bind:this={figuraInput} onchange={(e) => (figuraArchivo = e.currentTarget.files?.[0] || null)} /></label>
        <label class="admin-field">ID local<input bind:value={figuraForm.id} placeholder="fig-1" /></label>
        <label class="admin-field">Texto alternativo<input bind:value={figuraForm.alt} /></label>
        <label class="admin-field">Leyenda<input bind:value={figuraForm.leyenda} /></label>
        <button class="admin-btn small" type="button" disabled={figuraBusy} onclick={agregarFiguraEjercicio}>Agregar figura</button>
      </div>
    </div>
  {/if}
</div>
