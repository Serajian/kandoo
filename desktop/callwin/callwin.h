#include <stdbool.h>

// callwin_allow lets the page of this NSWindow open the window of a call. It has to run
// on the main thread, once. It returns false when Wails no longer looks as expected.
bool callwin_allow(void *window);
