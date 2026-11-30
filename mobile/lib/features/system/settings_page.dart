import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/session_controller.dart';
import '../../core/config/app_config.dart';
import '../../core/i18n/i18n.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/company_profile.dart';
import '../../data/repositories/company_repository.dart';
import '../../shared/widgets/lan_server_picker.dart';
import '../notifications/notification_center_controller.dart';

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
    final canViewNotifications =
        capabilities?.can(Perm.notificationView) ?? false;
    final notificationsConnected = ref.watch(
      notificationCenterProvider.select((state) => state.wsConnected),
    );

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
        if (capabilities?.can(Perm.companyView) ?? false) ...[
          const SizedBox(height: 20),
          _CompanyProfileCard(
            canManage: capabilities?.can(Perm.companyManage) ?? false,
          ),
        ],
        if (canViewNotifications) ...[
          const SizedBox(height: 20),
          _SectionLabel(strings('settings.notifications')),
          Card(
            child: Column(
              children: [
                ListTile(
                  key: const ValueKey('settings_notification_center'),
                  leading: Icon(
                    Icons.notifications_outlined,
                    color: scheme.primary,
                  ),
                  title: Text(strings('settings.notificationCenter')),
                  subtitle: Text(strings('settings.notificationCenterHint')),
                  trailing: const Icon(Icons.chevron_right),
                  onTap: () => context.go('/notifications'),
                ),
                const Divider(),
                ListTile(
                  leading: Icon(
                    Icons.shield_outlined,
                    color: scheme.onSurfaceVariant,
                  ),
                  title: Text(strings('settings.notificationRules')),
                  subtitle: Text(strings('settings.notificationRulesHint')),
                ),
              ],
            ),
          ),
          const SizedBox(height: 8),
          Card(
            child: ListTile(
              leading: Icon(
                notificationsConnected
                    ? Icons.wifi_tethering
                    : Icons.wifi_tethering_off_outlined,
                color: notificationsConnected
                    ? scheme.primary
                    : scheme.onSurfaceVariant,
              ),
              title: Text(strings('settings.notificationRealtime')),
              subtitle: Text(strings('settings.notificationRealtimeHint')),
              trailing: Text(
                notificationsConnected
                    ? strings('notifications.realtimeOn')
                    : strings('notifications.realtimeOff'),
                style: theme.textTheme.labelSmall?.copyWith(
                  color: notificationsConnected
                      ? scheme.primary
                      : scheme.onSurfaceVariant,
                ),
              ),
            ),
          ),
        ],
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
          'StockForge · 移动端',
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

class _CompanyProfileCard extends ConsumerWidget {
  const _CompanyProfileCard({required this.canManage});

  final bool canManage;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final profile = ref.watch(companyProfileProvider);

    return Card(
      child: profile.when(
        data: (data) => ListTile(
          leading: Icon(Icons.business_outlined, color: scheme.primary),
          title: const Text('公司信息'),
          subtitle: Text(
            _companySummary(data),
            maxLines: 3,
            overflow: TextOverflow.ellipsis,
          ),
          trailing: canManage
              ? IconButton(
                  tooltip: '编辑公司信息',
                  icon: const Icon(Icons.edit_outlined),
                  onPressed: () => _editCompany(context, ref, data),
                )
              : null,
        ),
        loading: () => const ListTile(
          leading: SizedBox(
            width: 24,
            height: 24,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
          title: Text('公司信息'),
          subtitle: Text('读取中…'),
        ),
        error: (error, _) => ListTile(
          leading: Icon(Icons.error_outline, color: scheme.error),
          title: const Text('公司信息'),
          subtitle: Text(
            _companyError(error),
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
          ),
          trailing: TextButton(
            onPressed: () => ref.invalidate(companyProfileProvider),
            child: const Text('重试'),
          ),
        ),
      ),
    );
  }

  Future<void> _editCompany(
    BuildContext context,
    WidgetRef ref,
    CompanyProfile profile,
  ) async {
    final saved = await showDialog<bool>(
      context: context,
      builder: (_) => _CompanyProfileDialog(profile: profile),
    );
    if (saved == true) {
      ref.invalidate(companyProfileProvider);
    }
  }
}

class _CompanyProfileDialog extends ConsumerStatefulWidget {
  const _CompanyProfileDialog({required this.profile});

  final CompanyProfile profile;

  @override
  ConsumerState<_CompanyProfileDialog> createState() =>
      _CompanyProfileDialogState();
}

class _CompanyProfileDialogState extends ConsumerState<_CompanyProfileDialog> {
  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _name;
  late final TextEditingController _phone;
  late final TextEditingController _address;
  bool _saving = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _name = TextEditingController(text: widget.profile.name);
    _phone = TextEditingController(text: widget.profile.phone ?? '');
    _address = TextEditingController(text: widget.profile.address ?? '');
  }

  @override
  void dispose() {
    _name.dispose();
    _phone.dispose();
    _address.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    if (_saving || !(_formKey.currentState?.validate() ?? false)) {
      return;
    }
    setState(() {
      _saving = true;
      _error = null;
    });
    final profile = widget.profile;
    final input = CompanyProfileInput(
      name: _name.text.trim(),
      shortName: profile.shortName ?? '',
      address: _address.text.trim(),
      phone: _phone.text.trim(),
      email: profile.email ?? '',
      taxNo: profile.taxNo ?? '',
      bankName: profile.bankName ?? '',
      bankAccount: profile.bankAccount ?? '',
      website: profile.website ?? '',
    );
    try {
      await ref.read(companyRepositoryProvider).updateCompany(input);
      if (!mounted) return;
      Navigator.of(context).pop(true);
    } on ApiException catch (error) {
      if (mounted) {
        setState(() {
          _saving = false;
          _error = error.message;
        });
      }
    } catch (_) {
      if (mounted) {
        setState(() {
          _saving = false;
          _error = '保存失败，请稍后重试';
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: const Text('编辑公司信息'),
      content: SingleChildScrollView(
        child: Form(
          key: _formKey,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              TextFormField(
                controller: _name,
                autofocus: true,
                maxLength: 128,
                decoration: const InputDecoration(labelText: '公司名称'),
                validator: (value) {
                  final text = value?.trim() ?? '';
                  if (text.isEmpty) return '请填写公司名称';
                  return null;
                },
              ),
              TextFormField(
                controller: _phone,
                maxLength: 32,
                keyboardType: TextInputType.phone,
                decoration: const InputDecoration(labelText: '联系电话'),
              ),
              TextFormField(
                controller: _address,
                maxLength: 255,
                maxLines: 2,
                decoration: const InputDecoration(labelText: '公司地址'),
              ),
              if (_error != null) ...[
                const SizedBox(height: 8),
                Align(
                  alignment: Alignment.centerLeft,
                  child: Text(
                    _error!,
                    style: TextStyle(
                      color: Theme.of(context).colorScheme.error,
                    ),
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: _saving ? null : () => Navigator.of(context).pop(),
          child: const Text('取消'),
        ),
        FilledButton(
          onPressed: _saving ? null : _save,
          child: Text(_saving ? '保存中…' : '保存'),
        ),
      ],
    );
  }
}

String _companySummary(CompanyProfile profile) {
  final lines = <String>[
    if (profile.name.isNotEmpty) profile.name,
    if (profile.phone?.isNotEmpty ?? false) '电话 ${profile.phone}',
    if (profile.address?.isNotEmpty ?? false) profile.address!,
  ];
  return lines.isEmpty ? '未填写' : lines.join('\n');
}

String _companyError(Object error) {
  if (error is ApiException) return error.message;
  return '读取失败，请稍后重试';
}
