<script>
    let {
        id = "",
        checked = $bindable(false),
        disabled = false,
        ariaLabel = "",
        onchange = null
    } = $props();
</script>

<label class="inline-flex items-center cursor-pointer">
    <input
        {id}
        type="checkbox"
        class="switch-input sr-only"
        bind:checked
        {disabled}
        aria-label={ariaLabel || undefined}
        onchange={(e) => onchange && onchange(e.currentTarget.checked)}
    />
    <span class="switch" aria-hidden="true"></span>
</label>
