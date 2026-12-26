#ifndef GOMITSUAMI_LOADER_H
#define GOMITSUAMI_LOADER_H

/* Opens a library, or gives NULL and why, for the caller to free. */
void* go_open_library(const char* path, char** message);
/* Takes the core's functions from a library that go_open_library gave. */
void go_load_library(void* library);
void go_forget_library(void);

#endif
