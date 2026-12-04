/* A valid .so without pme_provider_get, for the missing-symbol test. */

int not_a_provider(void) { return 42; }
