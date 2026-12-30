#include <stdbool.h>

enum { macaccess_notifications, macaccess_microphone, macaccess_camera, macaccess_sound };
enum { macaccess_unknown, macaccess_unasked, macaccess_denied, macaccess_given };

int macaccess_state(int what);

// macaccess_ask waits for the answer of the user, so it never runs on the main thread.
void macaccess_ask(int what);
