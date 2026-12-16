<script>
  import AddProfessorForm from '$lib/AddProfessorForm.svelte';
</script>

<svelte:head><title>Agregar profesor | Bisontontos</title></svelte:head>

<h1>Agregar un profesor</h1>
<p>¿No encuentras a tu profesor en la lista? Agrégalo aquí. Se creará con la etiqueta <span class="badge unverified">No verificado</span> y se vinculará automáticamente cuando aparezca en el PDF oficial de horarios.</p>

<AddProfessorForm showIntro={false} />
