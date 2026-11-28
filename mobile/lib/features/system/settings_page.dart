import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/session_controller.dart';
import '../../core/config/app_config.dart';
import '../../core/i18n/i18n.dart';
import '../../shared/widgets/lan_server_picker.dart';

class SettingsPage extends ConsumerWidget {
  const SettingsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(sessionControllerProvider);
    final strings = ref.watch(stringsProvider);
    final language = ref.watch(languageProvider);
    final capabilities = session.capabilities;
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final roles = capabilities?.user.roles ?? const <String>[];

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
      children: [
        _SectionLabel(strings('settings.connection')),
        Card(
          child: Column(
            children: [
              ListTile(
                leading: Icon(Icons.dns_outlined, color: scheme.primary),
                title: Text(strings('settings.server')),
                subtitle: Text(
                  session.serverUrl,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                trailing: IconButton(
                  tooltip: strings('settings.editServer'),
                  onPressed: () => _editServerUrl(context, ref),
                  icon: const Icon(Icons.edit_outlined),
                ),
              ),
              const Divider(),
              ListTile(
                leading: Icon(
                  Icons.info_outline,
                  color: scheme.onSurfaceVariant,
                ),
                title: Text(strings('settings.clientVersion')),
                subtitle: Text(
                  '${AppConfig.clientVersion} · API ${AppConfig.apiPrefix}',
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 20),
        _SectionLabel(strings('settings.language')),
        Card(
          child: ListTile(
            leading: Icon(Icons.translate_outlined, color: scheme.primary),
            title: Text(strings('settings.language')),
            subtitle: Text(strings('settings.languageHint')),
            trailing: DropdownButton<AppLanguage>(
              value: language,
              underline: const SizedBox.shrink(),
              items: [
                for (final option in AppLanguage.values)
                  DropdownMenuItem<AppLanguage>(
                    value: option,
                    child: Text(option.label),
                  ),
              ],
              onChanged: (value) {
                if (value != null) {
                  ref.read(languageProvider.notifier).set(value);
                }
              },
            ),
          ),
        ),
        const SizedBox(height: 20),
        _SectionLabel(strings('settings.account')),
        Card(
          child: Column(
            children: [
              ListTile(
                leading: CircleAvatar(
                  backgroundColor: scheme.secondaryContainer,
                  foregroundColor: scheme.onSecondaryContainer,
                  child: Text(
                    session.displayName.isEmpty
                        ? '?'
                        : String.fromCharCodes(
                            session.displayName.runes.take(1),
                          ),
                    style: const TextStyle(fontWeight: FontWeight.w700),
                  ),
                ),
                title: Text(session.displayName),
                subtitle: Text(roles.isEmpty ? '未分配角色' : roles.join('、')),
              ),
              const Divider(),
              ListTile(
                leading: Icon(
                  Icons.verified_user_outlined,
                  color: scheme.onSurfaceVariant,
                ),
                title: Text(strings('settings.capabilities')),
                subtitle: Text(
                  '${capabilities?.permissions.length ?? 0} 项权限 · '
                  '${capabilities?.dataScopes.length ?? 0} 个数据范围 · '
                  'version ${capabilities?.permissionVersion ?? 0}',
                ),
              ),
              const Divider(),
              ListTile(
                leading: Icon(
                  Icons.dns_outlined,
                  color: scheme.onSurfaceVariant,
                ),
                title: Text(strings('settings.serverVersion')),
                subtitle: Text(capabilities?.serverVersion ?? '未返回'),
              ),
            ],
          ),
        ),
        const SizedBox(height: 20),
        _SectionLabel(strings('settings.security')),
        Card(
          child: Column(
            children: [
              ListTile(
                leading: Icon(
                  Icons.key_outlined,
                  color: scheme.onSurfaceVariant,
                ),
                title: Text(strings('settings.refreshToken')),
                subtitle: const Text('保存在系统安全存储（Keychain / Keystore）'),
              ),
              const Divider(),
              ListTile(
                leading: Icon(
                  Icons.memory_outlined,
                  color: scheme.onSurfaceVariant,
                ),
                title: Text(strings('settings.accessToken')),
                subtitle: const Text('仅保存在内存，应用退出即失效'),
              ),
              const Divider(),
              ListTile(
                leading: Icon(
                  Icons.lock_outline,
                  color: scheme.onSurfaceVariant,
                ),
                title: Text(strings('settings.transport')),
                subtitle: const Text('生产环境必须使用 HTTPS；移动端不持有业务规则'),
              ),
            ],
          ),
        ),
        const SizedBox(height: 24),
        FilledButton.tonalIcon(
          style: FilledButton.styleFrom(
            backgroundColor: scheme.errorContainer,
            foregroundColor: scheme.onErrorContainer,
            minimumSize: const Size.fromHeight(52),
          ),
          onPressed: () => _confirmLogout(context, ref),
          icon: const Icon(Icons.logout, size: 19),
          label: Text(strings('settings.logout')),
        ),
        const SizedBox(height: 12),
        Text(
          'StockForge M1 · 移动端',
          textAlign: TextAlign.center,
          style: theme.textTheme.bodySmall?.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }

  Future<void> _confirmLogout(BuildContext context, WidgetRef ref) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: const Text('退出登录'),
        content: const Text('退出后需要重新输入账号密码，未提交的编辑内容将丢失。'),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: const Text('退出'),
          ),
        ],
      ),
    );
    if (confirmed == true) {
      await ref.read(sessionControllerProvider.notifier).logout();
    }
  }

  Future<void> _editServerUrl(BuildContext context, WidgetRef ref) async {
    final strings = ref.read(stringsProvider);
    final current = ref.read(sessionControllerProvider).serverUrl;
    final controller = TextEditingController(text: current);
    final formKey = GlobalKey<FormState>();

    final result = await showDialog<String>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(strings('settings.server')),
        content: Form(
          key: formKey,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              TextFormField(
                controller: controller,
                keyboardType: TextInputType.url,
                autocorrect: false,
                autofocus: true,
                decoration: const InputDecoration(
                  labelText: '地址',
                  hintText: 'https://stockforge.example.com',
                ),
                validator: (value) {
                  final text = value?.trim() ?? '';
                  if (text.isEmpty) return '请填写服务器地址';
                  if (!AppConfig.isValidServerUrl(text)) {
                    return '请输入 http(s):// 开头的有效地址';
                  }
                  return null;
                },
              ),
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerLeft,
                child: OutlinedButton.icon(
                  onPressed: () async {
                    final picked = await showLanServerPicker(dialogContext);
                    if (picked != null) controller.text = picked;
                  },
                  icon: const Icon(Icons.wifi_find_outlined, size: 18),
                  label: const Text('扫描局域网'),
                ),
              ),
              const SizedBox(height: 8),
              Text(
                '修改后当前会话将退出，需要重新登录。',
                style: Theme.of(dialogContext).textTheme.bodySmall?.copyWith(
                  color: Theme.of(dialogContext).colorScheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () {
              if (formKey.currentState?.validate() ?? false) {
                Navigator.of(dialogContext).pop(controller.text.trim());
              }
            },
            child: const Text('保存'),
          ),
        ],
      ),
    );

    controller.dispose();
    if (result == null || result == current) return;
    await ref.read(sessionControllerProvider.notifier).updateServerUrl(result);
  }
}

class _SectionLabel extends StatelessWidget {
  const _SectionLabel(this.label);

  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.only(left: 4, bottom: 8),
      child: Text(
        label,
        style: theme.textTheme.labelMedium?.copyWith(
          color: theme.colorScheme.onSurfaceVariant,
          fontWeight: FontWeight.w700,
          letterSpacing: 0.6,
        ),
      ),
    );
  }
}
