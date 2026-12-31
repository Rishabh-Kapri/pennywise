"""Copies the kernel's binder sources here, changed to load as a module: python3 shim.py <drivers/android/>"""
import sys
import re
fns=['__wake_up_pollfree','can_nice','file_close_fd','put_ipc_ns','security_binder_set_context_mgr','security_binder_transaction','security_binder_transfer_binder','security_binder_transfer_file','task_work_add','zap_page_range_single']
K=sys.argv[1]
h='''/* Looks up the kernel functions binder uses that aren't exported to modules. */
#ifndef PW_SHIM_H
#define PW_SHIM_H
#include <linux/kprobes.h>
#include <linux/security.h>
#include <linux/ipc_namespace.h>
#include <linux/task_work.h>
#include <linux/fdtable.h>
#include <linux/file.h>
#include <linux/mm.h>
#include <linux/wait.h>
#include <linux/sched.h>
#include <linux/nsproxy.h>
#include <linux/init_task.h>
struct pw_syms {
'''+''.join(f'\ttypeof(&{f}) f_{f};\n' for f in fns)+'''};
extern struct pw_syms pw_syms;
int pw_resolve(void);
#ifndef PW_SHIM_IMPL
'''+''.join(f'#define {f}(...) pw_syms.f_{f}(__VA_ARGS__)\n' for f in fns)+'''#define wake_up_pollfree(wq) do { if (waitqueue_active(wq)) pw_syms.f___wake_up_pollfree(wq); } while (0)
#define init_ipc_ns (*init_task.nsproxy->ipc_ns)
#endif
#endif
'''
open('shim.h','w').write(h)
open('shim.c','w').write('''#define PW_SHIM_IMPL
#include <linux/module.h>
#include "shim.h"
struct pw_syms pw_syms;
int pw_resolve(void)
{
	struct kprobe kp = { .symbol_name = "kallsyms_lookup_name" };
	unsigned long (*look)(const char *);
	int err = register_kprobe(&kp);
	if (err)
		return err;
	look = (void *)kp.addr;
	unregister_kprobe(&kp);
'''+''.join(f'\tpw_syms.f_{f} = (void *)look("{f}");\n\tif (!pw_syms.f_{f}) {{ pr_err("binder: no {f}\\n"); return -ENOENT; }}\n' for f in fns)+'''	return 0;
}
''')
for f in ('binder.c','binder_alloc.c','binderfs.c'):
    s=open(K+f).read(); i=[m.end() for m in re.finditer(r'^#include .*$',s,re.M)]
    # after the last include of the leading block; binder.c includes its trace header at the end again
    first_code=s.index('static HLIST_HEAD') if f=='binder.c' else s.index('{')
    j=max(e for e in i if e < first_code)
    s=s[:j]+'\n#include "shim.h"\n'+s[j:]
    if f=='binder.c':
        a='static int __init binder_init(void)\n{'; assert a in s
        k=s.index(a); e=s.index('ret = binder_alloc_shrinker_init();',k)
        s=s[:e]+'ret = pw_resolve();\n\tif (ret)\n\t\treturn ret;\n\n\t'+s[e:]
    if f=='binder_alloc.c': s=s.replace('module_param_named(debug_mask','module_param_named(alloc_debug_mask')
    open(f,'w').write(s)
open('Makefile','w').write('''obj-m := binder_linux.o
binder_linux-y := binder.o binder_alloc.o binderfs.o shim.o
ccflags-y += -I$(src) -DCONFIG_ANDROID_BINDER_IPC=1 -DCONFIG_ANDROID_BINDERFS=1 -DCONFIG_ANDROID_BINDER_DEVICES='"binder,hwbinder,vndbinder"' -Wno-error
''')
