#include <stdbool.h>

bool macsound_can(void);

// macsound_start begins to listen. The samples, 32-bit floats of one channel, come
// out of *out, which the caller closes after macsound_stop. *out ends when the sound
// of the Mac changes its form. It returns NULL and what failed in *step and *code.
void *macsound_start(int *out, double *rate, const char **step, int *code);
void macsound_stop(void *listener);
