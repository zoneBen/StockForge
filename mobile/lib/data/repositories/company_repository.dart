import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/company_profile.dart';

/// Reads and updates the tenant company profile.
class CompanyRepository {
  const CompanyRepository(this._api);

  final ApiClient _api;

  Future<CompanyProfile> getCompany() async {
    final envelope = await _api.get<CompanyProfile>(
      '/api/v1/company',
      decode: CompanyProfile.fromJson,
    );
    return envelope.data;
  }

  Future<CompanyProfile> updateCompany(CompanyProfileInput input) async {
    final envelope = await _api.put<CompanyProfile>(
      '/api/v1/company',
      body: input.toJson(),
      decode: CompanyProfile.fromJson,
    );
    return envelope.data;
  }
}

final companyRepositoryProvider = Provider<CompanyRepository>(
  (ref) => CompanyRepository(ref.watch(apiClientProvider)),
);

final companyProfileProvider = FutureProvider.autoDispose<CompanyProfile>((
  ref,
) {
  return ref.watch(companyRepositoryProvider).getCompany();
});
