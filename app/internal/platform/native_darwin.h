// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

#include <stdint.h>

void kd_run_tray(uintptr_t handle);
void kd_stop_tray(void);
char *kd_fonts(void);
char *kd_frontmost(void);
char *kd_running_apps(void);
int kd_focus(const char *name);
int kd_can_post(void);
int kd_hotkey(int key, unsigned int modifiers);
int kd_type(const uint16_t *text, int length);
int kd_media(int key);
